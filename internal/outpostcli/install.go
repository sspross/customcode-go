package outpostcli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/setting"
)

const (
	programName        = "outpost"
	installCommandName = "install"
	installUsage       = "Usage: outpost install --token <token> --url <url>"
	usageExitCode      = 2
	logPathTilde       = outpostpath.DirectoryTilde + "/outpost.log"
)

var (
	enrollTokenSetting = setting.Setting{
		Flag:     "token",
		Required: true,
		Help:     "one-time enroll token, as the enroll dialog and customcode enroll-command print it",
	}
	enrollURLSetting = setting.Setting{
		Flag:     "url",
		Required: true,
		Help:     "URL of the server this Machine enrolls with",
	}
)

func InstallCommand(thisMachine func() (outpostservice.Host, error)) cli.Command {
	command := cli.Command{
		Name:     installCommandName,
		Summary:  "enroll this Machine with an enroll token and install the Outpost as a service",
		Settings: []setting.Setting{enrollTokenSetting, enrollURLSetting},
	}
	command.Run = func(args []string, stdout, stderr io.Writer) int {
		return install(thisMachine, command.Flags(programName, io.Discard), args, stdout, stderr)
	}
	return command
}

func install(thisMachine func() (outpostservice.Host, error), flags *setting.Flags, args []string, stdout, stderr io.Writer) int {
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, installUsage)
		return usageExitCode
	}
	token, serverURL := flags.String(enrollTokenSetting), flags.String(enrollURLSetting)
	if token == "" || serverURL == "" {
		_, _ = fmt.Fprintln(stderr, installUsage)
		return usageExitCode
	}
	host, err := thisMachine()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	if _, err := os.Stat(outpostpath.Binary(host.HomeDirectory)); err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: the Outpost binary must be at %s before it is installed: %v\n", outpostpath.BinaryTilde, err)
		return failureExitCode
	}
	configPath, err := outpost.ConfigPath(func(string) string { return "" }, host.HomeDirectory)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	ctx, stopListening := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopListening()

	hostname, _ := os.Hostname()
	enrollment, err := outpost.Enroll(ctx, serverURL, token, hostname)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	if err := outpost.WriteConfig(configPath, enrollment.Config); err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	_, _ = fmt.Fprintf(stdout, "Enrolled this Machine as %q.\n", enrollment.MachineName)

	outcome, err := outpostservice.Install(ctx, host)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: the Machine is enrolled, but the service could not be installed: %v\n"+
			"Fix the cause and run the install command again with a fresh token, or start the Outpost in the foreground:\n  %s\n",
			err, outpostservice.ForegroundCommand)
		return failureExitCode
	}
	reportOutcome(outcome, host, stdout, stderr)
	return 0
}

func reportOutcome(outcome outpostservice.Outcome, host outpostservice.Host, stdout, stderr io.Writer) {
	switch outcome.Supervisor {
	case outpostservice.Systemd:
		_, _ = fmt.Fprintf(stdout, "The Outpost runs as the systemd user service %s.\n", outpostservice.SystemdUnitName)
		if outcome.LingeringOff {
			_, _ = fmt.Fprintf(stderr, "Warning: lingering is off for %s, so the Outpost stops when you log out and does not start at boot. Turn it on with:\n  %s\n",
				host.Username, outpostservice.EnableLingeringCommand(host.Username))
		}
	case outpostservice.Launchd:
		_, _ = fmt.Fprintf(stdout, "The Outpost runs as the LaunchAgent %s. Its log is %s.\n", outpostservice.LaunchAgentLabel, logPathTilde)
		if outcome.OutsideGUISession {
			_, _ = fmt.Fprintln(stderr, "Warning: this Machine has no GUI login session, so the Outpost was started outside one. "+
				"After a reboot it starts again only once you have logged in at the screen.")
		}
	default:
		_, _ = fmt.Fprintf(stdout, "No systemd user session or launchd was found, so no service was installed and the Outpost is not running.\n"+
			"Start it in the foreground, or put this command under your own supervisor:\n  %s\n", outpostservice.ForegroundCommand)
	}
}
