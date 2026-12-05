package servercli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	programName              = "customcode"
	serveCommandName         = "serve"
	failureExitCode          = 1
	usageExitCode            = 2
	readHeaderTimeoutSeconds = 10
	shutdownTimeoutSeconds   = 10
)

func serveCommand() cli.Command {
	return cli.Command{
		Name:    serveCommandName,
		Summary: "run the server",
		Settings: []setting.Setting{
			dataDirSetting, listenSetting, portSetting, urlSetting, outpostURLSetting,
			tlsCertificateSetting, tlsKeySetting, dropDirSetting,
		},
		Run: runServe,
	}
}

func runServe(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return Serve(ctx, args, stdout, stderr)
}

func Serve(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := serveCommand().Flags(programName, stderr)
	if err := flags.Parse(args); err != nil {
		return usageExitCode
	}
	dataDir := flags.String(dataDirSetting)
	network := networkSettingsOf(flags)
	certificateFiles := tlsSettingsOf(flags)
	if dataDir == "" {
		return serveFailed(stderr, errNoDataDir, usageExitCode)
	}
	bindAddress, err := network.bindAddress()
	if err != nil {
		return serveFailed(stderr, err, usageExitCode)
	}
	outpostURL, err := network.separateOutpostURL()
	if err != nil {
		return serveFailed(stderr, err, usageExitCode)
	}
	if err := certificateFiles.complete(); err != nil {
		return serveFailed(stderr, err, usageExitCode)
	}
	wrapListener, err := certificateFiles.listenerWrap(stderr)
	if err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	startContext := context.WithoutCancel(ctx)
	opened, err := store.Open(startContext, dataDir)
	if err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	defer func() { _ = opened.Close() }()
	schemaVersion, err := opened.SchemaVersion(startContext)
	if err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	_, _ = fmt.Fprintf(stdout, "database ready in %s at schema version %s\n", dataDir, schemaVersion)
	config := httpserver.NewConfigStore(opened)
	if err := agentconfig.WriteToStore(startContext, config); err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}

	listener, err := (&net.ListenConfig{}).Listen(startContext, "tcp", bindAddress)
	if err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	defer func() { _ = listener.Close() }()
	boundAddress, isTCP := listener.Addr().(*net.TCPAddr)
	if !isTCP {
		return serveFailed(stderr, fmt.Errorf("listener address %s is not TCP", listener.Addr()), failureExitCode)
	}
	url, err := resolveURL(startContext, opened, flags.String(urlSetting), boundAddress.Port)
	if err != nil {
		return serveFailed(stderr, err, usageExitCode)
	}
	handler, err := httpserver.NewHandler(httpserver.Dependencies{
		Store: opened, URL: url, OutpostURL: outpostURL, Config: config, DataDirectory: dataDir, DropDirectory: flags.String(dropDirSetting),
	})
	if err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	_, _ = fmt.Fprintf(stdout, "listening on %s, URL %s\n", boundAddress, url)
	if err := printSetupLinkWhileNoAccountExists(startContext, opened, url, stdout); err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	if err := serveUntilDone(ctx, wrapListener(listener), handler); err != nil {
		return serveFailed(stderr, err, failureExitCode)
	}
	return 0
}

func serveUntilDone(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeoutSeconds * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeoutSeconds*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		_ = server.Close()
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func serveFailed(stderr io.Writer, err error, exitCode int) int {
	_, _ = fmt.Fprintf(stderr, "customcode %s: %v\n", serveCommandName, err)
	return exitCode
}
