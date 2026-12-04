package servercli

import (
	"errors"
	"io"

	"github.com/sspross/customcode-go/internal/cli"
)

const resetPasswordCommandName = "reset-password"

var errNoAccountYet = errors.New("no account exists yet, run customcode " + setupLinkCommandName)

func resetPasswordCommand() cli.Command {
	return cli.Command{
		Name:     resetPasswordCommandName,
		Summary:  "print a setup link that replaces username and password when used",
		Settings: setupLinkSettings,
		Run:      runResetPassword,
	}
}

func runResetPassword(args []string, stdout, stderr io.Writer) int {
	return printNewSetupLink(resetPasswordCommand(), refusedWhileNoAccountExists, args, stdout, stderr)
}

func refusedWhileNoAccountExists(accountExists bool) error {
	if !accountExists {
		return errNoAccountYet
	}
	return nil
}
