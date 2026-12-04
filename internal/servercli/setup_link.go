package servercli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/store"
)

const setupLinkCommandName = "setup-link"

var errAccountExists = errors.New("an account exists already")

func setupLinkCommand() cli.Command {
	return cli.Command{
		Name:    setupLinkCommandName,
		Summary: "print a new setup link and invalidate the previous one",
		Run:     runSetupLink,
	}
}

func runSetupLink(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("customcode "+setupLinkCommandName, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataDir := addDataDirFlag(flags)
	port := addPortFlag(flags)
	url := addURLFlag(flags)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	if *dataDir == "" {
		return setupLinkFailed(stderr, errNoDataDir, usageExitCode)
	}
	serverPort, err := parsePort(*port)
	if err != nil {
		return setupLinkFailed(stderr, err, usageExitCode)
	}
	ctx := context.Background()
	opened, err := store.Open(ctx, *dataDir)
	if err != nil {
		return setupLinkFailed(stderr, err, failureExitCode)
	}
	defer func() { _ = opened.Close() }()
	serverURL, err := resolveURL(ctx, opened, *url, serverPort)
	if err != nil {
		return setupLinkFailed(stderr, err, usageExitCode)
	}
	exists, err := account.Exists(ctx, opened)
	if err != nil {
		return setupLinkFailed(stderr, err, failureExitCode)
	}
	if exists {
		return setupLinkFailed(stderr, errAccountExists, failureExitCode)
	}
	link, err := account.IssueSetupLink(ctx, opened, serverURL)
	if err != nil {
		return setupLinkFailed(stderr, err, failureExitCode)
	}
	_, _ = fmt.Fprintln(stdout, link)
	return 0
}

func setupLinkFailed(stderr io.Writer, err error, exitCode int) int {
	_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", setupLinkCommandName, err)
	return exitCode
}

func printSetupLinkWhileNoAccountExists(ctx context.Context, opened *store.Store, serverURL string, stdout io.Writer) error {
	exists, err := account.Exists(ctx, opened)
	if err != nil || exists {
		return err
	}
	link, err := account.UnusedSetupLink(ctx, opened, serverURL)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "setup link: %s\n", link)
	return nil
}
