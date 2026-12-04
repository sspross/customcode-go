package outpostcli

import (
	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostservice"
)

func Commands() []cli.Command {
	return []cli.Command{
		cli.VersionCommand(),
		runCommand(),
		InstallCommand(outpostservice.ThisMachine),
		UninstallCommand(outpostservice.ThisMachine),
		statuslineCommandOfThisProcess(),
		selfTestCommand(),
	}
}
