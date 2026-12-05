package servercli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/store"
)

const setupLinkCommandName = "setup-link"

var errAccountExists = errors.New("an account exists already")

func setupLinkCommand() cli.Command {
	return cli.Command{
		Name:     setupLinkCommandName,
		Summary:  "print a new setup link and invalidate the previous one",
		Settings: setupLinkSettings,
		Run:      runSetupLink,
	}
}

var setupLinkSettings = []setting.Setting{dataDirSetting, portSetting, urlSetting}

func runSetupLink(args []string, stdout, stderr io.Writer) int {
	return printNewSetupLink(setupLinkCommand(), refusedOnceAnAccountExists, args, stdout, stderr)
}

func refusedOnceAnAccountExists(accountExists bool) error {
	if accountExists {
		return errAccountExists
	}
	return nil
}

func printNewSetupLink(command cli.Command, refusal func(accountExists bool) error, args []string, stdout, stderr io.Writer) int {
	failed := func(err error, exitCode int) int {
		_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", command.Name, err)
		return exitCode
	}
	flags := command.Flags(programName, stderr)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	dataDir := flags.String(dataDirSetting)
	if dataDir == "" {
		return failed(errNoDataDir, usageExitCode)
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
