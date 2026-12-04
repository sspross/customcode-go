package servercli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	enrollCommandName   = "enroll-command"
	machineNameFlagName = "name"
)

var errNoMachineName = errors.New("no Machine name given: pass --" + machineNameFlagName)

func enrollCommandCommand() cli.Command {
	return cli.Command{
		Name:    enrollCommandName,
		Summary: "print the one-time command that enrolls a Machine, as the enroll dialog shows it",
		Run:     runEnrollCommand,
	}
}

func runEnrollCommand(args []string, stdout, stderr io.Writer) int {
	failed := func(err error, exitCode int) int {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", enrollCommandName, err)
		return exitCode
	}
	hostname, _ := os.Hostname()
	flags := flag.NewFlagSet("customcode "+enrollCommandName, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataDir := addDataDirFlag(flags)
	port := addPortFlag(flags)
	url := addURLFlag(flags)
	machineName := flags.String(machineNameFlagName, hostname,
		"name of the Machine; one that exists already is re-enrolled (default: this host's name)")
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	if *dataDir == "" {
		return failed(errNoDataDir, usageExitCode)
	}
	if *machineName == "" {
		return failed(errNoMachineName, usageExitCode)
	}
	serverPort, err := parsePort(*port)
	if err != nil {
		return failed(err, usageExitCode)
	}
	ctx := context.Background()
	opened, err := store.Open(ctx, *dataDir)
	if err != nil {
		return failed(err, failureExitCode)
	}
	defer func() { _ = opened.Close() }()
	serverURL, err := resolveURL(ctx, opened, *url, serverPort)
	if err != nil {
		return failed(err, usageExitCode)
	}
	enrollment, err := workspace.EnrollmentForMachineNamed(ctx, opened, serverURL, *machineName)
	if err != nil {
		return failed(err, failureExitCode)
	}
	if enrollment.ThisMachineOnly {
		_, _ = fmt.Fprintf(stderr, "customcode %s: the URL is %s, so this command works on this machine only\n", enrollCommandName, serverURL)
	}
	_, _ = fmt.Fprintln(stdout, enrollment.InstallCommand)
	return 0
}
