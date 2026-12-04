package outpostcli

import "github.com/sspross/customcode-go/internal/cli"

func Commands() []cli.Command {
	return []cli.Command{
		cli.VersionCommand(),
		runCommand(),
	}
}
