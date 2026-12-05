package outpostcli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/osupdates"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostconfig"
	"github.com/sspross/customcode-go/internal/outpostdrop"
	"github.com/sspross/customcode-go/internal/outpostpty"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/outposttunnel"
	"github.com/sspross/customcode-go/internal/repostatus"
	"github.com/sspross/customcode-go/internal/setting"
)

const failureExitCode = 1

var (
	configPathSetting = setting.Setting{
		EnvVar:  outpost.ConfigPathEnvVar,
		Default: outpost.DefaultConfigPathTilde,
		Help: "file holding the server's endpoints and this Machine's credential; " +
			"install always writes the default path, so a service started from another path is set up by hand",
	}
	logLevelSetting = setting.Setting{
		EnvVar:  "CUSTOMCODE_OUTPOST_LOG_LEVEL",
		Default: "info",
		Help:    "lowest level the Outpost logs: debug, info, warn or error",
	}
)

func runCommand() cli.Command {
	return cli.Command{
		Name:     "run",
		Summary:  "connect to the server and serve this Machine until stopped",
		Settings: []setting.Setting{configPathSetting, logLevelSetting, upgradeWindowSetting},
		Run:      run,
	}
}

func run(_ []string, _, stderr io.Writer) int {
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: logLevel(os.Getenv(logLevelSetting.EnvVar))}))
	client, terminals, tunnel, err := newClient(logger)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	ctx, stopListening := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopListening()
	UninstallOnRequest(client, outpostservice.ThisMachine, logger, stopListening)
	_ = client.Run(ctx)
	terminals.Close()
	tunnel.Close()
	logger.Info("stopped")
	return 0
}

func newClient(logger *slog.Logger) (*outpost.Client, *outpostpty.Manager, *outposttunnel.Tunnel, error) {
	homeDirectory, _ := os.UserHomeDir()
	configPath, err := outpost.ConfigPath(os.Getenv, homeDirectory)
	if err != nil {
		return nil, nil, nil, err
	}
	config, err := outpost.LoadConfig(configPath)
	if err != nil {
		return nil, nil, nil, err
	}
	hostname, _ := os.Hostname()
	terminals := outpostpty.New(outpostpty.Options{HomeDirectory: homeDirectory, Logger: logger})
	configDirs := outpostconfig.New(outpostconfig.Options{HomeDirectory: homeDirectory, Logger: logger})
	client, err := outpost.New(config, outpost.Options{
		Config:       configDirs.States,
		Hostname:     hostname,
		BinarySHA256: runningBinarySHA256(logger),
		ConfigPath:   configPath,
		Terminals:    terminals.Terminals,
		Logger:       logger,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	terminals.Register(client)
	registerUpgrades(client, logger)
	outpostdrop.New(outpostdrop.Options{HomeDirectory: homeDirectory, Logger: logger}).Register(client)
	tools := harnessprobe.NewReporter(harnessprobe.ReporterOptions{Config: configDirs.States, Logger: logger})
	tools.Register(client)
	configDirs.Register(client, tools.Report)
	repostatus.New(repostatus.Options{HomeDirectory: homeDirectory, LoginPath: tools.LoginPath, Logger: logger}).Register(client)
	osupdates.NewReporter(osupdates.ReporterOptions{Machine: osupdates.ThisMachine(), Logger: logger}).Register(client)
	tunnel := outposttunnel.New(outposttunnel.Options{HomeDirectory: homeDirectory, LoginPath: tools.LoginPath, Logger: logger})
	tunnel.Register(client)
	return client, terminals, tunnel, nil
}

func runningBinarySHA256(logger *slog.Logger) string {
	executable, err := os.Executable()
	if err != nil {
		logger.Warn("the running binary is unknown, so hello carries no hash", "error", err)
		return ""
	}
	digest, err := outpost.FileSHA256(executable)
	if err != nil {
		logger.Warn("the running binary cannot be read, so hello carries no hash", "error", err)
		return ""
	}
	return digest
}

func logLevel(name string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.TrimSpace(name))); err != nil {
		return slog.LevelInfo
	}
	return level
}
