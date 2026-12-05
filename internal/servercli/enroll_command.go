package servercli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/workspace"
)

const enrollCommandName = "enroll-command"

var machineNameSetting = setting.Setting{
	Flag:        "name",
	DefaultText: "this host's name",
	Help:        "name of the Machine; one that exists already is re-enrolled",
}

var errNoMachineName = errors.New("no Machine name given: pass --" + machineNameSetting.Flag)

func enrollCommandSubcommand() cli.Command {
	return cli.Command{
		Name:     enrollCommandName,
		Summary:  "print the one-time command that enrolls a Machine, as the enroll dialog shows it",
		Settings: []setting.Setting{dataDirSetting, portSetting, urlSetting, machineNameSetting},
		Run:      runEnrollCommand,
	}
}

func runEnrollCommand(args []string, stdout, stderr io.Writer) int {
	failed := func(err error, exitCode int) int {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", enrollCommandName, err)
		return exitCode
	}
	flags := enrollCommandSubcommand().Flags(programName, stderr)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	dataDir := flags.String(dataDirSetting)
	if dataDir == "" {
		return failed(errNoDataDir, usageExitCode)
	}
	machineName, _ := os.Hostname()
	if flags.Given(machineNameSetting) {
		machineName = flags.String(machineNameSetting)
	}
	if machineName == "" {
		return failed(errNoMachineName, usageExitCode)
	}
	serverPort, err := parsePort(flags.String(portSetting))
	if err != nil {
		return failed(err, usageExitCode)
	}
	ctx := context.Background()
	opened, err := store.Open(ctx, dataDir)
	if err != nil {
		return failed(err, failureExitCode)
	}
	defer func() { _ = opened.Close() }()
	serverURL, err := resolveURL(ctx, opened, flags.String(urlSetting), serverPort)
	if err != nil {
		return failed(err, usageExitCode)
	}
	enrollment, err := workspace.EnrollmentForMachineNamed(ctx, opened, serverURL, machineName)
	if err != nil {
		return failed(err, failureExitCode)
	}
	if enrollment.ThisMachineOnly {
		_, _ = fmt.Fprintf(stderr, "customcode %s: the URL is %s, so this command works on this machine only\n", enrollCommandName, serverURL)
	}
	_, _ = fmt.Fprintln(stdout, enrollment.InstallCommand)
	return 0
}
