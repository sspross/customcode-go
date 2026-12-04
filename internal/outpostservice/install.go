package outpostservice

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Supervisor string

const (
	NoSupervisor Supervisor = "none"
	Systemd      Supervisor = "systemd"
	Launchd      Supervisor = "launchd"
)

const (
	linuxOS  = "linux"
	darwinOS = "darwin"

	systemctlBinary = "systemctl"
	loginctlBinary  = "loginctl"
	launchctlBinary = "launchctl"
	userScopeFlag   = "--user"
	lingeringIsOn   = "Linger=yes"

	unloadPollLimit            = 50
	unloadPollMilliseconds     = 100
	commandTimeoutSeconds      = 30
	launchdGUIDomainPrefix     = "gui/"
	launchdUserDomainPrefix    = "user/"
	enableLingeringSubcommand  = "enable-linger"
	disableLingeringSubcommand = "disable-linger"
	lingeringRecordMode        = 0o600
)

type Host struct {
	OS            string
	HomeDirectory string
	Username      string
	UID           int
	Run           func(ctx context.Context, name string, args ...string) (string, error)
	Sleep         func(time.Duration)
}

type Outcome struct {
	Supervisor        Supervisor
	LingeringOff      bool
	OutsideGUISession bool
}

func ThisMachine() (Host, error) {
	homeDirectory, err := os.UserHomeDir()
	if err != nil {
		return Host{}, fmt.Errorf("home directory: %w", err)
	}
	current, err := user.Current()
	if err != nil {
		return Host{}, fmt.Errorf("current user: %w", err)
	}
	return Host{
		OS:            runtime.GOOS,
		HomeDirectory: homeDirectory,
		Username:      current.Username,
		UID:           os.Getuid(),
		Run:           runCommand,
		Sleep:         time.Sleep,
	}, nil
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeoutSeconds*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(output), err
}

func EnableLingeringCommand(username string) string {
	return "sudo " + loginctlBinary + " " + enableLingeringSubcommand + " " + username
}

func DisableLingeringCommand(username string) string {
	return "sudo " + loginctlBinary + " " + disableLingeringSubcommand + " " + username
}

func SwitchLingeringOff(ctx context.Context, host Host) error {
	return host.mustRun(ctx, loginctlBinary, disableLingeringSubcommand, host.Username)
}

func Detect(ctx context.Context, host Host) Supervisor {
	switch host.OS {
	case darwinOS:
		return Launchd
	case linuxOS:
		if _, err := host.Run(ctx, systemctlBinary, userScopeFlag, "show-environment"); err == nil {
			return Systemd
		}
	}
	return NoSupervisor
}

func Install(ctx context.Context, host Host) (Outcome, error) {
	switch Detect(ctx, host) {
	case Systemd:
		return installSystemdUnit(ctx, host)
	case Launchd:
		return installLaunchAgent(ctx, host)
	default:
		return Outcome{Supervisor: NoSupervisor}, nil
	}
}

func (host Host) mustRun(ctx context.Context, name string, args ...string) error {
	output, err := host.Run(ctx, name, args...)
	if err != nil {
		command := strings.Join(append([]string{name}, args...), " ")
		return fmt.Errorf("%s: %w: %s", command, err, strings.TrimSpace(output))
	}
	return nil
}

func writeServiceFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), serviceDirectoryMode); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), serviceFileMode)
}

func installSystemdUnit(ctx context.Context, host Host) (Outcome, error) {
	outcome := Outcome{Supervisor: Systemd}
	if err := writeServiceFile(SystemdUnitPath(host.HomeDirectory), SystemdUnit()); err != nil {
		return outcome, err
	}
	for _, args := range [][]string{
		{userScopeFlag, "daemon-reload"},
		{userScopeFlag, "enable", SystemdUnitName},
		{userScopeFlag, "restart", SystemdUnitName},
	} {
		if err := host.mustRun(ctx, systemctlBinary, args...); err != nil {
			return outcome, err
		}
	}
	outcome.LingeringOff = !ensureLingering(ctx, host)
	return outcome, nil
}

func ensureLingering(ctx context.Context, host Host) bool {
	state, err := host.Run(ctx, loginctlBinary, "show-user", host.Username, "--property=Linger")
	if err == nil && strings.TrimSpace(state) == lingeringIsOn {
		return true
	}
	wasOff := err == nil
	if _, err = host.Run(ctx, loginctlBinary, enableLingeringSubcommand, host.Username); err != nil {
		return false
	}
	if wasOff {
		recordThatLingeringWasSwitchedOn(host.HomeDirectory)
	}
	return true
}

func recordThatLingeringWasSwitchedOn(homeDirectory string) {
	path := LingeringRecordPath(homeDirectory)
	if os.MkdirAll(filepath.Dir(path), privateDirectoryMode) == nil {
		_ = os.WriteFile(path, nil, lingeringRecordMode)
	}
}

func LaunchdGUIDomain(uid int) string {
	return launchdGUIDomainPrefix + strconv.Itoa(uid)
}

func LaunchdUserDomain(uid int) string {
	return launchdUserDomainPrefix + strconv.Itoa(uid)
}

func UnloadLaunchAgent(ctx context.Context, host Host) {
	for _, domain := range []string{LaunchdGUIDomain(host.UID), LaunchdUserDomain(host.UID)} {
		target := domain + "/" + LaunchAgentLabel
		_, _ = host.Run(ctx, launchctlBinary, "bootout", target)
		for range unloadPollLimit {
			if _, err := host.Run(ctx, launchctlBinary, "print", target); err != nil {
				break
			}
			host.Sleep(unloadPollMilliseconds * time.Millisecond)
		}
	}
}

func installLaunchAgent(ctx context.Context, host Host) (Outcome, error) {
	outcome := Outcome{Supervisor: Launchd}
	UnloadLaunchAgent(ctx, host)
	if err := os.MkdirAll(filepath.Dir(LogPath(host.HomeDirectory)), privateDirectoryMode); err != nil {
		return outcome, err
	}
	plistPath := LaunchAgentPath(host.HomeDirectory)
	if err := writeServiceFile(plistPath, LaunchAgent(host.HomeDirectory)); err != nil {
		return outcome, err
	}
	if _, err := host.Run(ctx, launchctlBinary, "bootstrap", LaunchdGUIDomain(host.UID), plistPath); err == nil {
		return outcome, nil
	}
	outcome.OutsideGUISession = true
	return outcome, host.mustRun(ctx, launchctlBinary, "bootstrap", LaunchdUserDomain(host.UID), plistPath)
}
