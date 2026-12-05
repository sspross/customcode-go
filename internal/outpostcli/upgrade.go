package outpostcli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostupgrade"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/version"
)

var upgradeWindowSetting = setting.Setting{
	EnvVar:  "CUSTOMCODE_OUTPOST_UPGRADE_WINDOW_SECONDS",
	Default: strconv.Itoa(outpostupgrade.DefaultConnectWindowSeconds),
	Help:    "seconds an upgraded Outpost has to reach the server before the previous build runs again",
}

func init() {
	outpost.RegisterFeature(func(client *outpost.Client, machine outpost.Machine) {
		registerUpgrades(client, machine.Logger)
	})
}

func registerUpgrades(client *outpost.Client, logger *slog.Logger) {
	binaryPath, err := os.Executable()
	if err != nil {
		logger.Warn("the running binary is unknown, so this Outpost cannot upgrade itself", "error", err)
		return
	}
	windowSeconds, _ := strconv.Atoi(os.Getenv(upgradeWindowSetting.EnvVar))
	outpostupgrade.New(outpostupgrade.Options{
		BinaryPath:    binaryPath,
		RunningSHA256: runningBinarySHA256(logger),
		ConnectWindow: time.Duration(windowSeconds) * time.Second,
		Logger:        logger,
	}).Register(client)
}

func selfTestCommand() cli.Command {
	return cli.Command{
		Name:    outpostpath.SelfTestSubcommand,
		Summary: "check that this build runs on this Machine; an upgrade runs this, exit code 0 means it does",
		Run: func(_ []string, stdout, stderr io.Writer) int {
			if err := outpostupgrade.SelfTest(context.Background()); err != nil {
				_, _ = fmt.Fprintf(stderr, "outpost: self-test failed: %v\n", err)
				return failureExitCode
			}
			_, _ = fmt.Fprintf(stdout, "%s ok\n", version.Version)
			return 0
		},
	}
}
