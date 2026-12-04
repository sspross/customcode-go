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
	return printNewSetupLink(setupLinkCommandName, refusedOnceAnAccountExists, args, stdout, stderr)
}

func refusedOnceAnAccountExists(accountExists bool) error {
	if accountExists {
		return errAccountExists
	}
	return nil
}

func printNewSetupLink(commandName string, refusal func(accountExists bool) error, args []string, stdout, stderr io.Writer) int {
	failed := func(err error, exitCode int) int {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", commandName, err)
		return exitCode
	}
	flags := flag.NewFlagSet("customcode "+commandName, flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataDir := addDataDirFlag(flags)
	port := addPortFlag(flags)
	url := addURLFlag(flags)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	if *dataDir == "" {
		return failed(errNoDataDir, usageExitCode)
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
	exists, err := account.Exists(ctx, opened)
	if err != nil {
		return failed(err, failureExitCode)
	}
	if err := refusal(exists); err != nil {
		return failed(err, failureExitCode)
	}
	link, err := account.IssueSetupLink(ctx, opened, serverURL)
	if err != nil {
		return failed(err, failureExitCode)
	}
	_, _ = fmt.Fprintln(stdout, link)
	return 0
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
