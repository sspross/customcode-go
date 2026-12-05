package outposttunnel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	loginTimeoutSeconds   = 900
	installTimeoutSeconds = 120
	cleanupTimeoutSeconds = 120
	statusTimeoutSeconds  = 15
	probeIntervalSeconds  = 60
	privateDirectoryMode  = 0o700
	pathVariable          = "PATH"
	fileKeychainSetting   = "VSCODE_CLI_USE_FILE_KEYCHAIN=1"
	dataDirectoryFlag     = "--cli-data-dir"
	tunnelSubcommand      = "tunnel"
	stepLabelPrefix       = "code tunnel "
)

var (
	errNoTunnelName       = errors.New("the server sent no tunnel name")
	errNoCLIForRestart    = errors.New("no VS Code CLI on this Machine: disable and enable the tunnel")
	loginArguments        = []string{"user", "login", "--provider", "github"}
	serviceUninstallStep  = []string{"service", "uninstall"}
	cleanupStepsInOrder   = [][]string{serviceUninstallStep, {"unregister"}, {"user", "logout"}}
	workOfHomeDirectories sync.Map
)

func serviceInstallArguments(name string) []string {
	return []string{"service", "install", "--name", name, "--accept-server-license-terms"}
}

type Options struct {
	HomeDirectory string
	Environ       func() []string
	LoginPath     func(ctx context.Context) string
	HTTPClient    func() (*http.Client, error)
	Platform      Platform
	Wait          func(ctx context.Context) (connected bool)
	Logger        *slog.Logger
}

type Tunnel struct {
	options Options
	work    *sync.Mutex

	reporting     sync.Mutex
	lock          sync.Mutex
	state         wire.EditorTunnelStatus
	inFlight      bool
	desired       *wire.EditorTunnel
	abandonStep   context.CancelFunc
	workerRunning bool
	connection    int
	send          func(wire.Message) error

	lifetime context.Context
	end      context.CancelFunc
	workers  sync.WaitGroup
}

func New(options Options) *Tunnel {
	if options.Environ == nil {
		options.Environ = os.Environ
	}
	if options.HTTPClient == nil {
		options.HTTPClient = gatedHTTPClient
	}
	if options.Platform == (Platform{}) {
		options.Platform = Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	}
	if options.Wait == nil {
		options.Wait = waitOneProbeInterval
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	lifetime, end := context.WithCancel(context.Background())
	return &Tunnel{options: options, work: workOf(options.HomeDirectory), state: off, lifetime: lifetime, end: end}
}

func (tunnel *Tunnel) Close() {
	tunnel.lock.Lock()
	tunnel.end()
	tunnel.desired = nil
	tunnel.lock.Unlock()
	tunnel.workers.Wait()
}

func workOf(homeDirectory string) *sync.Mutex {
	work, _ := workOfHomeDirectories.LoadOrStore(homeDirectory, &sync.Mutex{})
	return work.(*sync.Mutex)
}

func gatedHTTPClient() (*http.Client, error) {
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		return nil, err
	}
	return gate.HTTPClient(), nil
}

func waitOneProbeInterval(ctx context.Context) (connected bool) {
	timer := time.NewTimer(probeIntervalSeconds * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (tunnel *Tunnel) Register(client *outpost.Client) {
	client.Handle(wire.EditorTunnel{}.Type(), func(_ context.Context, _ *outpost.Session, message wire.Message) error {
		if frame, isFrame := message.(wire.EditorTunnel); isFrame {
			tunnel.Apply(frame)
		}
		return nil
	})
	client.OnConnect(func(ctx context.Context, session *outpost.Session) {
		go tunnel.ReportWhileConnected(ctx, session.Send)
	})
}

func (tunnel *Tunnel) Apply(frame wire.EditorTunnel) {
	switch frame.Action {
	case wire.EditorTunnelEnable, wire.EditorTunnelRestart, wire.EditorTunnelDisable:
	default:
		tunnel.options.Logger.Warn("editor tunnel: ignoring an unknown action", "action", frame.Action)
		return
	}
	tunnel.lock.Lock()
	defer tunnel.lock.Unlock()
	if tunnel.lifetime.Err() != nil {
		return
	}
	tunnel.desired = &frame
	if tunnel.abandonStep != nil {
		tunnel.abandonStep()
	}
	if !tunnel.workerRunning {
		tunnel.workerRunning = true
		tunnel.workers.Go(tunnel.applyLatestFrames)
	}
}

func (tunnel *Tunnel) takeLatestFrame() (frame *wire.EditorTunnel, ctx context.Context, done func()) {
	tunnel.lock.Lock()
	defer tunnel.lock.Unlock()
	frame, tunnel.desired = tunnel.desired, nil
	if frame == nil {
		tunnel.workerRunning = false
		return nil, nil, nil
	}
	ctx, abandon := context.WithCancel(tunnel.lifetime)
	tunnel.abandonStep = abandon
	return frame, ctx, func() {
		tunnel.lock.Lock()
		defer tunnel.lock.Unlock()
		tunnel.abandonStep = nil
		abandon()
	}
}

func (tunnel *Tunnel) applyLatestFrames() {
	for {
		frame, ctx, done := tunnel.takeLatestFrame()
		if frame == nil {
			return
		}
		switch frame.Action {
		case wire.EditorTunnelEnable:
			tunnel.bringUp(ctx, frame.Action, func(environment []string) error { return tunnel.loginAndInstall(ctx, environment, frame.Name) })
		case wire.EditorTunnelRestart:
			tunnel.bringUp(ctx, frame.Action, func(environment []string) error { return tunnel.reinstall(ctx, environment, frame.Name) })
		default:
			tunnel.disable()
		}
		done()
	}
}

func (tunnel *Tunnel) bringUp(ctx context.Context, action string, steps func(environment []string) error) {
	tunnel.work.Lock()
	defer tunnel.work.Unlock()
	logger := tunnel.options.Logger
	if ctx.Err() != nil {
		logger.Info("editor tunnel: superseded by a later frame", "action", action)
		return
	}
	tunnel.setInFlight(true)
	defer tunnel.setInFlight(false)
	tunnel.report(wire.EditorTunnelStatus{State: wire.EditorTunnelInstalling})
	err := steps(tunnel.environment(ctx))
	switch {
	case ctx.Err() != nil:
		logger.Info("editor tunnel: superseded by a later frame", "action", action)
	case err != nil:
		tunnel.report(failed(err.Error()))
	default:
		tunnel.report(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	}
}

func (tunnel *Tunnel) loginAndInstall(ctx context.Context, environment []string, name string) error {
	if name == "" {
		return errNoTunnelName
	}
	cli, err := tunnel.ensureCLI(ctx, environment)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(DataDirectory(tunnel.options.HomeDirectory), privateDirectoryMode); err != nil {
		return fmt.Errorf("the tunnel's data directory cannot be made: %w", err)
	}
	login := tunnel.step(cli, environment, loginTimeoutSeconds, loginArguments...)
	var reportOnce sync.Once
	login.OnOutput = func(completeLines string) {
		verificationURL, deviceCode, found := ParseDeviceCode(completeLines)
		if !found || ctx.Err() != nil {
			return
		}
		reportOnce.Do(func() {
			tunnel.report(wire.EditorTunnelStatus{State: wire.EditorTunnelAwaitingLogin, DeviceCode: deviceCode, VerificationURL: verificationURL})
		})
	}
	if _, err := login.Run(ctx); err != nil {
		return err
	}
	_, err = tunnel.step(cli, environment, installTimeoutSeconds, serviceInstallArguments(name)...).Run(ctx)
	return err
}

func (tunnel *Tunnel) reinstall(ctx context.Context, environment []string, name string) error {
	if name == "" {
		return errNoTunnelName
	}
	cli, found := FindCLI(tunnel.options.HomeDirectory, valueOf(environment, pathVariable))
	if !found {
		return errNoCLIForRestart
	}
	if _, err := tunnel.step(cli, environment, cleanupTimeoutSeconds, serviceUninstallStep...).Run(ctx); err != nil {
		if ctx.Err() != nil {
			return err
		}
		tunnel.options.Logger.Warn("editor tunnel: step failed", "error", err.Error())
	}
	_, err := tunnel.step(cli, environment, installTimeoutSeconds, serviceInstallArguments(name)...).Run(ctx)
	return err
}

func (tunnel *Tunnel) ensureCLI(ctx context.Context, environment []string) (string, error) {
	if cli, found := FindCLI(tunnel.options.HomeDirectory, valueOf(environment, pathVariable)); found {
		return cli, nil
	}
	client, err := tunnel.options.HTTPClient()
	if err != nil {
		return "", err
	}
	tunnel.options.Logger.Info("editor tunnel: downloading the VS Code CLI")
	return DownloadCLI(ctx, client, tunnel.options.Platform, tunnel.options.HomeDirectory)
}

func (tunnel *Tunnel) disable() {
	tunnel.work.Lock()
	defer tunnel.work.Unlock()
	ctx := tunnel.lifetime
	for _, failure := range remove(ctx, tunnel.options.HomeDirectory, tunnel.environment(ctx)).failures() {
		tunnel.options.Logger.Warn("editor tunnel: teardown step failed", "error", failure.Error())
	}
	tunnel.report(off)
}

func (tunnel *Tunnel) environment(ctx context.Context) []string {
	environment := tunnel.options.Environ()
	path := valueOf(environment, pathVariable)
	if tunnel.options.LoginPath != nil {
		path = tunnel.options.LoginPath(ctx)
	}
	return withFileKeychain(harnessprobe.EnvironmentWithPath(environment, path))
}

func withFileKeychain(environment []string) []string {
	return append(environment[:len(environment):len(environment)], fileKeychainSetting)
}

func valueOf(environment []string, name string) string {
	value := ""
	for _, entry := range environment {
		if entryName, entryValue, _ := strings.Cut(entry, "="); entryName == name {
			value = entryValue
		}
	}
	return value
}

func (tunnel *Tunnel) step(cli string, environment []string, timeoutSeconds int, arguments ...string) Step {
	return stepOf(tunnel.options.HomeDirectory, cli, environment, timeoutSeconds, arguments...)
}

func stepOf(homeDirectory, cli string, environment []string, timeoutSeconds int, arguments ...string) Step {
	return Step{
		Label:       stepLabelPrefix + strings.Join(arguments, " "),
		Argv:        append([]string{cli, dataDirectoryFlag, DataDirectory(homeDirectory), tunnelSubcommand}, arguments...),
		Environment: environment,
		Timeout:     time.Duration(timeoutSeconds) * time.Second,
	}
}

func (tunnel *Tunnel) setInFlight(inFlight bool) {
	tunnel.lock.Lock()
	defer tunnel.lock.Unlock()
	tunnel.inFlight = inFlight
}

func (tunnel *Tunnel) remembered() (state wire.EditorTunnelStatus, inFlight bool) {
	tunnel.lock.Lock()
	defer tunnel.lock.Unlock()
	return tunnel.state, tunnel.inFlight
}

func (tunnel *Tunnel) report(state wire.EditorTunnelStatus) {
	tunnel.reporting.Lock()
	defer tunnel.reporting.Unlock()
	tunnel.lock.Lock()
	tunnel.state = state
	send := tunnel.send
	tunnel.lock.Unlock()
	tunnel.options.Logger.Info("editor tunnel", "state", state.State, "error", state.Error)
	if send == nil {
		return
	}
	if err := send(state); err != nil {
		tunnel.options.Logger.Debug("editor tunnel: status not sent", "error", err.Error())
	}
}

func (tunnel *Tunnel) connected(send func(wire.Message) error) (disconnected func()) {
	tunnel.lock.Lock()
	defer tunnel.lock.Unlock()
	tunnel.connection++
	connection := tunnel.connection
	tunnel.send = send
	return func() {
		tunnel.lock.Lock()
		defer tunnel.lock.Unlock()
		if tunnel.connection == connection {
			tunnel.send = nil
		}
	}
}

func (tunnel *Tunnel) ReportWhileConnected(ctx context.Context, send func(context.Context, wire.Message) error) {
	disconnected := tunnel.connected(func(message wire.Message) error { return send(ctx, message) })
	defer disconnected()
	firstReport := true
	for {
		remembered, inFlight := tunnel.remembered()
		switch {
		case inFlight && firstReport:
			_ = send(ctx, remembered)
		case !inFlight:
			probed := tunnel.probe(ctx)
			if ctx.Err() != nil {
				return
			}
			if remembered, _ = tunnel.remembered(); firstReport || probed != remembered {
				tunnel.report(probed)
			}
		}
		firstReport = false
		if !tunnel.options.Wait(ctx) {
			return
		}
	}
}

func (tunnel *Tunnel) probe(ctx context.Context) wire.EditorTunnelStatus {
	tunnel.work.Lock()
	defer tunnel.work.Unlock()
	probed := tunnel.probeStatus(ctx)
	if remembered, _ := tunnel.remembered(); remembered.State == wire.EditorTunnelFailed && probed.State != wire.EditorTunnelRunning {
		return remembered
	}
	return probed
}

func (tunnel *Tunnel) probeStatus(ctx context.Context) wire.EditorTunnelStatus {
	if !EnabledBefore(tunnel.options.HomeDirectory) {
		return off
	}
	environment := tunnel.environment(ctx)
	cli, found := FindCLI(tunnel.options.HomeDirectory, valueOf(environment, pathVariable))
	if !found {
		return off
	}
	output, err := tunnel.step(cli, environment, statusTimeoutSeconds, "status").Run(ctx)
	if err != nil {
		return failed(err.Error())
	}
	return ParseStatus(output)
}
