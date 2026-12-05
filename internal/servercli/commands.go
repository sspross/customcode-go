package servercli

import "github.com/sspross/customcode-go/internal/cli"

func Commands() []cli.Command {
	return []cli.Command{
		serveCommand(),
		setupLinkCommand(),
		resetPasswordCommand(),
		enrollCommandSubcommand(),
		tailscaleCommand(),
		cli.VersionCommand(),
	}
}
