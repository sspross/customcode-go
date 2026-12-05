package outpostupgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	DefaultConnectWindowSeconds = 120
	downloadTimeoutSeconds      = 300
	selfTestTimeoutSeconds      = 30
	maxDownloadBytes            = 1 << 30
	busyBinaryAttempts          = 20
	busyBinaryPauseMS           = 50
)

type Options struct {
	BinaryPath    string
	RunningSHA256 string
	Arguments     []string
	Fetch         func(ctx context.Context, path string) (*http.Response, error)
	Exec          func(binaryPath string, arguments, environment []string) error
	Now           func() time.Time
	ConnectWindow time.Duration
	Logger        *slog.Logger
}

type Upgrader struct {
	binaryPath    string
	runningSHA256 string
	arguments     []string
	fetch         func(ctx context.Context, path string) (*http.Response, error)
	exec          func(binaryPath string, arguments, environment []string) error
	now           func() time.Time
	connectWindow time.Duration
	logger        *slog.Logger

	lock      sync.Mutex
	upgrading bool
	onTrial   bool
}

func New(options Options) *Upgrader {
	upgrader := &Upgrader{
		binaryPath:    options.BinaryPath,
		runningSHA256: options.RunningSHA256,
		arguments:     options.Arguments,
		fetch:         options.Fetch,
		exec:          options.Exec,
		now:           options.Now,
		connectWindow: options.ConnectWindow,
		logger:        options.Logger,
	}
	if upgrader.arguments == nil {
		upgrader.arguments = os.Args[1:]
	}
	if upgrader.exec == nil {
		upgrader.exec = syscall.Exec
	}
	if upgrader.now == nil {
		upgrader.now = time.Now
	}
	if upgrader.connectWindow <= 0 {
		upgrader.connectWindow = DefaultConnectWindowSeconds * time.Second
	}
	if upgrader.logger == nil {
		upgrader.logger = slog.New(slog.DiscardHandler)
	}
	return upgrader
}

func (upgrader *Upgrader) Register(client *outpost.Client) {
	if upgrader.fetch == nil {
		upgrader.fetch = client.Fetch
	}
	client.Handle(wire.Upgrade{}.Type(), upgrader.handleUpgrade)
	client.OnConnect(upgrader.connected)
	upgrader.startTrial()
}

func (upgrader *Upgrader) startTrial() {
	recorded, exists := readState(upgrader.binaryPath)
	if !exists || recorded.State != statePending {
		return
	}
	if upgrader.runningSHA256 != "" && recorded.SHA256 != upgrader.runningSHA256 {
		upgrader.logger.Warn("dropping the record of an upgrade that never started", "version", recorded.Version)
		upgrader.logClearState()
		return
	}
	upgrader.lock.Lock()
	upgrader.onTrial = true
	upgrader.lock.Unlock()
	remaining := time.Unix(recorded.SwappedAtUnixSeconds, 0).Add(upgrader.connectWindow).Sub(upgrader.now())
	upgrader.logger.Info("upgraded; the previous build returns unless the server answers", "version", recorded.Version, "within", max(remaining, 0).String())
	time.AfterFunc(max(remaining, 0), func() { upgrader.fallBack(recorded) })
}

func (upgrader *Upgrader) connected(ctx context.Context, session *outpost.Session) {
	upgrader.lock.Lock()
	defer upgrader.lock.Unlock()
	if upgrader.onTrial {
		upgrader.onTrial = false
		upgrader.logClearState()
		upgrader.logger.Info("upgrade confirmed: the server answered")
		return
	}
	if recorded, exists := readState(upgrader.binaryPath); exists && recorded.State == stateFailed {
		upgrader.send(ctx, session, failureOf(recorded))
	}
}

func (upgrader *Upgrader) fallBack(swapped state) {
	upgrader.lock.Lock()
	defer upgrader.lock.Unlock()
	if !upgrader.onTrial {
		return
	}
	upgrader.onTrial = false
	previousPath := upgrader.binaryPath + PreviousSuffix
	if _, err := os.Stat(previousPath); err != nil {
		upgrader.logger.Error("the server did not answer and no previous build is kept; staying on this build", "error", err.Error())
		upgrader.logClearState()
		return
	}
	failed := state{
		State:   stateFailed,
		Version: swapped.Version,
		SHA256:  swapped.SHA256,
		Error:   fmt.Sprintf("the new build did not reach the server within %d seconds, so the previous build runs again", int(upgrader.connectWindow.Seconds())),
	}
	if err := writeState(upgrader.binaryPath, failed); err != nil {
		upgrader.logger.Error("cannot record the failed upgrade; staying on this build", "error", err.Error())
		return
	}
	if err := os.Rename(previousPath, upgrader.binaryPath); err != nil {
		upgrader.logger.Error("cannot put the previous build back; staying on this build", "error", err.Error())
		return
	}
	upgrader.logger.Error("the server did not answer; returning to the previous build", "failed_version", swapped.Version)
	if err := upgrader.replaceProcess(); err != nil {
		upgrader.logger.Error("cannot start the previous build", "error", err.Error())
	}
}

func (upgrader *Upgrader) handleUpgrade(ctx context.Context, session *outpost.Session, message wire.Message) error {
	target, isUpgrade := message.(wire.Upgrade)
	if !isUpgrade {
		return fmt.Errorf("outpostupgrade: upgrade handler got a %q message", message.Type())
	}
	upgrader.lock.Lock()
	busy := upgrader.upgrading || upgrader.onTrial
	if !busy {
		upgrader.upgrading = true
	}
	upgrader.lock.Unlock()
	if busy {
		upgrader.logger.Info("ignoring an upgrade while another one is under way", "version", target.Version)
		return nil
	}
	go func() {
		failure := upgrader.upgrade(ctx, target)
		upgrader.lock.Lock()
		upgrader.upgrading = false
		upgrader.lock.Unlock()
		if failure != nil {
			upgrader.send(ctx, session, *failure)
		}
	}()
	return nil
}

func (upgrader *Upgrader) upgrade(sessionCtx context.Context, target wire.Upgrade) *wire.UpgradeFailed {
	if target.SHA256 != "" && target.SHA256 == upgrader.runningSHA256 {
		upgrader.logger.Info("already running the offered build", "version", target.Version)
		return nil
	}
	if recorded, exists := readState(upgrader.binaryPath); exists && recorded.State == stateFailed {
		if recorded.SHA256 == target.SHA256 && !target.Retry {
			upgrader.logger.Info("not retrying a build that failed before", "version", target.Version)
			return new(failureOf(recorded))
		}
		upgrader.logClearState()
	}
	upgrader.logger.Info("upgrading", "version", target.Version)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(sessionCtx), (downloadTimeoutSeconds+selfTestTimeoutSeconds)*time.Second)
	defer cancel()
	downloadPath := upgrader.binaryPath + downloadSuffix
	defer func() { _ = os.Remove(downloadPath) }()
	if err := upgrader.download(ctx, target, downloadPath); err != nil {
		return upgrader.failure(target, err, forgetFailure)
	}
	if err := runSelfTest(ctx, downloadPath); err != nil {
		return upgrader.failure(target, err, recordFailure)
	}
	if err := upgrader.swap(target, downloadPath); err != nil {
		return upgrader.failure(target, err, forgetFailure)
	}
	err := upgrader.replaceProcess()
	if err == nil {
		return nil
	}
	restoreErr := os.Rename(upgrader.binaryPath+PreviousSuffix, upgrader.binaryPath)
	return upgrader.failure(target, errors.Join(fmt.Errorf("the new build could not be started: %w", err), restoreErr), recordFailure)
}

func (upgrader *Upgrader) download(ctx context.Context, target wire.Upgrade, downloadPath string) error {
	if !strings.HasPrefix(target.URL, "/") || strings.HasPrefix(target.URL, "//") {
		return fmt.Errorf("the download path %q is not a path on this Outpost's server", target.URL)
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeoutSeconds*time.Second)
	defer cancel()
	response, err := upgrader.fetch(ctx, target.URL)
	if err != nil {
		return fmt.Errorf("the download failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the download failed: the server answered %d", response.StatusCode)
	}
	_ = os.Remove(downloadPath)
	file, err := os.OpenFile(downloadPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700) //nolint:gosec // an executable only its owner may run
	if err != nil {
		return fmt.Errorf("the download cannot be written: %w", err)
	}
	digest := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(file, digest), io.LimitReader(response.Body, maxDownloadBytes))
	if err := errors.Join(copyErr, file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("the download failed: %w", err)
	}
	if downloaded := hex.EncodeToString(digest.Sum(nil)); downloaded != target.SHA256 {
		return fmt.Errorf("the downloaded build has SHA-256 %s, not the announced %s", downloaded, target.SHA256)
	}
	return nil
}

func runSelfTest(ctx context.Context, binaryPath string) error {
	ctx, cancel := context.WithTimeout(ctx, selfTestTimeoutSeconds*time.Second)
	defer cancel()
	var output []byte
	err := retryingWhileBusy(func() error {
		var runErr error
		output, runErr = exec.CommandContext(ctx, binaryPath, outpostpath.SelfTestSubcommand).CombinedOutput()
		return runErr
	})
	if err != nil {
		return fmt.Errorf("the self-test of the new build failed: %w: %s", err, lastLine(output))
	}
	return nil
}

func lastLine(output []byte) string {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	return lines[len(lines)-1]
}

func retryingWhileBusy(call func() error) error {
	var err error
	for range busyBinaryAttempts {
		if err = call(); !errors.Is(err, syscall.ETXTBSY) {
			return err
		}
		time.Sleep(busyBinaryPauseMS * time.Millisecond)
	}
	return err
}

func (upgrader *Upgrader) swap(target wire.Upgrade, downloadPath string) error {
	previousPath := upgrader.binaryPath + PreviousSuffix
	if err := keepCopy(upgrader.binaryPath, previousPath); err != nil {
		return fmt.Errorf("the running build cannot be kept as the previous one: %w", err)
	}
	pending := state{State: statePending, Version: target.Version, SHA256: target.SHA256, SwappedAtUnixSeconds: upgrader.now().Unix()}
	if err := writeState(upgrader.binaryPath, pending); err != nil {
		return fmt.Errorf("the upgrade cannot be recorded: %w", err)
	}
	if err := os.Rename(downloadPath, upgrader.binaryPath); err != nil {
		upgrader.logClearState()
		return fmt.Errorf("the new build cannot be moved into place: %w", err)
	}
	return nil
}

func keepCopy(sourcePath, copyPath string) error {
	if err := os.Remove(copyPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(sourcePath, copyPath); err == nil {
		return nil
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(copyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700) //nolint:gosec // an executable only its owner may run
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(target, source)
	return errors.Join(copyErr, target.Sync(), target.Close())
}

func (upgrader *Upgrader) replaceProcess() error {
	arguments := append([]string{upgrader.binaryPath}, upgrader.arguments...)
	return retryingWhileBusy(func() error {
		return upgrader.exec(upgrader.binaryPath, arguments, os.Environ())
	})
}

const (
	recordFailure = true
	forgetFailure = false
)

func (upgrader *Upgrader) failure(target wire.Upgrade, reason error, record bool) *wire.UpgradeFailed {
	failed := state{State: stateFailed, Version: target.Version, SHA256: target.SHA256, Error: reason.Error()}
	upgrader.logger.Error("upgrade failed; this build keeps serving", "version", target.Version, "error", failed.Error)
	if record {
		if err := writeState(upgrader.binaryPath, failed); err != nil {
			upgrader.logger.Error("cannot record the failed upgrade", "error", err.Error())
		}
	} else {
		upgrader.logClearState()
	}
	return new(failureOf(failed))
}

func failureOf(failed state) wire.UpgradeFailed {
	return wire.UpgradeFailed{Version: failed.Version, SHA256: failed.SHA256, Error: failed.Error}
}

func (upgrader *Upgrader) send(ctx context.Context, session *outpost.Session, message wire.Message) {
	if err := session.Send(ctx, message); err != nil {
		upgrader.logger.Info("the failed upgrade could not be reported on this connection", "error", err.Error())
	}
}

func (upgrader *Upgrader) logClearState() {
	if err := clearState(upgrader.binaryPath); err != nil {
		upgrader.logger.Error("cannot remove the upgrade record", "error", err.Error())
	}
}
