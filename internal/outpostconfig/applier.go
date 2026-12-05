package outpostconfig

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	applyAttempts       = 3
	retryBackoffSeconds = 5
	fetchTimeoutSeconds = 120
)

var (
	errURLNotAPathOnTheServer = errors.New("the URL is not a path on the server")
	errServerRefused          = errors.New("the server refused the fetch")
)

type Fetch func(ctx context.Context, path string) (*http.Response, error)

type ReportTools func(ctx context.Context, session *outpost.Session)

type Options struct {
	Fetch         Fetch
	HomeDirectory string
	Sleep         func(ctx context.Context, delay time.Duration) error
	Logger        *slog.Logger
}

type Applier struct {
	fetch         Fetch
	homeDirectory string
	sleep         func(ctx context.Context, delay time.Duration) error
	logger        *slog.Logger

	lock         sync.Mutex
	applying     map[string]*sync.Mutex
	applyFailure map[string]string
}

func New(options Options) *Applier {
	applier := &Applier{
		fetch:         options.Fetch,
		homeDirectory: options.HomeDirectory,
		sleep:         options.Sleep,
		logger:        options.Logger,
		applying:      map[string]*sync.Mutex{},
		applyFailure:  map[string]string{},
	}
	if applier.sleep == nil {
		applier.sleep = sleepUnlessDone
	}
	if applier.logger == nil {
		applier.logger = slog.New(slog.DiscardHandler)
	}
	return applier
}

func sleepUnlessDone(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (applier *Applier) Register(client *outpost.Client, reportTools ReportTools) {
	if applier.fetch == nil {
		applier.fetch = client.Fetch
	}
	client.Handle(wire.Sync{}.Type(), func(ctx context.Context, session *outpost.Session, message wire.Message) error {
		sync, isSync := message.(wire.Sync)
		if !isSync {
			return fmt.Errorf("outpostconfig: sync handler got a %q message", message.Type())
		}
		go func() {
			result := applier.Apply(context.WithoutCancel(ctx), sync)
			if err := session.Send(ctx, result); err != nil {
				applier.logger.Info("sync result not sent", "sync_id", sync.SyncID, "error", err.Error())
				return
			}
			if _, known := harness.ByKey(sync.Harness); known && reportTools != nil {
				reportTools(ctx, session)
			}
		}()
		return nil
	})
}

func (applier *Applier) States() wire.ConfigStates {
	applier.lock.Lock()
	defer applier.lock.Unlock()
	states := wire.ConfigStates{}
	for _, each := range harness.All() {
		var state wire.ConfigState
		if hash := applier.appliedHash(each); hash != "" {
			state.Hash = &hash
		}
		if failure, failed := applier.applyFailure[each.Key]; failed {
			state.Error = &failure
		}
		states[each.Key] = state
	}
	return states
}

func (applier *Applier) Apply(ctx context.Context, sync wire.Sync) wire.SyncResult {
	result := wire.SyncResult{SyncID: sync.SyncID, Harness: sync.Harness}
	h, known := harness.ByKey(sync.Harness)
	if !known {
		result.Error = fmt.Sprintf("unknown harness %q", sync.Harness)
		applier.logger.Warn("sync refused", "sync_id", sync.SyncID, "error", result.Error)
		return result
	}
	applying := applier.applyingLock(h.Key)
	applying.Lock()
	defer applying.Unlock()

	err := applier.applyWithRetries(ctx, h, sync)
	applier.lock.Lock()
	defer applier.lock.Unlock()
	if err != nil {
		result.Error = err.Error()
		applier.applyFailure[h.Key] = result.Error
		return result
	}
	delete(applier.applyFailure, h.Key)
	result.OK = true
	return result
}

func (applier *Applier) applyingLock(harnessKey string) *sync.Mutex {
	applier.lock.Lock()
	defer applier.lock.Unlock()
	if applier.applying[harnessKey] == nil {
		applier.applying[harnessKey] = &sync.Mutex{}
	}
	return applier.applying[harnessKey]
}

func (applier *Applier) applyWithRetries(ctx context.Context, h harness.Harness, sync wire.Sync) error {
	if !strings.HasPrefix(sync.URL, "/") || strings.HasPrefix(sync.URL, "//") {
		return errURLNotAPathOnTheServer
	}
	var err error
	for attempt := 1; attempt <= applyAttempts; attempt++ {
		var hash string
		hash, err = applier.applyOnce(ctx, h, sync.URL)
		if err == nil {
			applier.logger.Info("Config Dir applied", "sync_id", sync.SyncID, "harness", h.Key, "hash", hash)
			return nil
		}
		applier.logger.Warn("Config Dir apply failed", "sync_id", sync.SyncID, "harness", h.Key, "attempt", attempt, "attempts", applyAttempts, "error", err.Error())
		if attempt == applyAttempts {
			break
		}
		if applier.sleep(ctx, retryBackoffSeconds*time.Second) != nil {
			break
		}
	}
	return err
}

func (applier *Applier) applyOnce(ctx context.Context, h harness.Harness, url string) (string, error) {
	carried, err := applier.fetchPayload(ctx, url)
	if err != nil {
		return "", err
	}
	configDir := applier.configDir(h)
	if err := overlay(configDir, h, carried); err != nil {
		return "", err
	}
	if h.ConfigDirLinkTilde != "" {
		linkPath := outpostpath.FromTilde(applier.homeDirectory, h.ConfigDirLinkTilde)
		if err := linkConfigDir(linkPath, configDir, h); err != nil {
			return "", fmt.Errorf("link %s to the Config Dir: %w", h.ConfigDirLinkTilde, err)
		}
	}
	if h.SettingsMergeTargetTilde != "" {
		carriedSettings := filepath.Join(configDir, filepath.FromSlash(h.SettingsPath))
		realSettings := outpostpath.FromTilde(applier.homeDirectory, h.SettingsMergeTargetTilde)
		if err := mergeSettings(carriedSettings, realSettings); err != nil {
			return "", fmt.Errorf("merge the settings into %s: %w", h.SettingsMergeTargetTilde, err)
		}
	}
	if err := writeHash(configDir, carried.hash); err != nil {
		return "", err
	}
	return carried.hash, nil
}

func (applier *Applier) fetchPayload(ctx context.Context, url string) (payload, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeoutSeconds*time.Second)
	defer cancel()
	response, err := applier.fetch(ctx, url)
	if err != nil {
		return payload{}, fmt.Errorf("fetch the Config Dir tar: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return payload{}, fmt.Errorf("%w: %d %s", errServerRefused, response.StatusCode, http.StatusText(response.StatusCode))
	}
	return readPayload(response.Body)
}

func (applier *Applier) configDir(h harness.Harness) string {
	return outpostpath.FromTilde(applier.homeDirectory, h.ConfigDirTargetTilde)
}

func (applier *Applier) appliedHash(h harness.Harness) string {
	content, err := os.ReadFile(filepath.Join(applier.configDir(h), configpath.ReservedRootName))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func writeHash(configDir, hash string) error {
	root, err := os.OpenRoot(configDir)
	if err != nil {
		return fmt.Errorf("write the hash: %w", err)
	}
	defer func() { _ = root.Close() }()
	if err := writeAtomically(root, configpath.ReservedRootName, []byte(hash+"\n")); err != nil {
		return fmt.Errorf("write the hash: %w", err)
	}
	return nil
}
