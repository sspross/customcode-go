package outpostdrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	fetchTimeoutSeconds      = 120
	dropDirectoryPermissions = 0o700
	droppedFilePermissions   = 0o600
	homeShorthand            = "~"
)

var (
	errNameLeavesTheDirectory = errors.New("the name is not a plain file name")
	errDirectoryNotAbsolute   = errors.New("the directory is not an absolute path")
	errURLNotAPathOnTheServer = errors.New("the URL is not a path on the server")
	errServerRefused          = errors.New("the server refused the fetch")
)

type Fetch func(ctx context.Context, path string) (*http.Response, error)

type Options struct {
	Fetch         Fetch
	HomeDirectory string
	Logger        *slog.Logger
}

type Receiver struct {
	fetch         Fetch
	homeDirectory string
	logger        *slog.Logger
}

func New(options Options) *Receiver {
	receiver := &Receiver{fetch: options.Fetch, homeDirectory: options.HomeDirectory, logger: options.Logger}
	if receiver.logger == nil {
		receiver.logger = slog.New(slog.DiscardHandler)
	}
	return receiver
}

func (receiver *Receiver) Register(client *outpost.Client) {
	if receiver.fetch == nil {
		receiver.fetch = client.Fetch
	}
	client.Handle(wire.Drop{}.Type(), func(ctx context.Context, session *outpost.Session, message wire.Message) error {
		drop, isDrop := message.(wire.Drop)
		if !isDrop {
			return fmt.Errorf("outpostdrop: drop handler got a %q message", message.Type())
		}
		go func() {
			if err := session.Send(ctx, receiver.Receive(ctx, drop)); err != nil {
				receiver.logger.Info("drop result not sent", "drop_id", drop.DropID, "error", err.Error())
			}
		}()
		return nil
	})
}

func (receiver *Receiver) Receive(ctx context.Context, drop wire.Drop) wire.DropResult {
	result := wire.DropResult{DropID: drop.DropID, TerminalID: drop.TerminalID}
	path, err := receiver.land(ctx, drop)
	if err != nil {
		receiver.logger.Info("drop failed", "drop_id", drop.DropID, "error", err.Error())
		result.Error = err.Error()
		return result
	}
	receiver.logger.Info("drop landed", "drop_id", drop.DropID, "path", path)
	result.OK = true
	result.Path = path
	return result
}

func (receiver *Receiver) land(ctx context.Context, drop wire.Drop) (path string, err error) {
	if drop.Name == "" || drop.Name == "." || drop.Name == ".." || strings.ContainsAny(drop.Name, `/\`) {
		return "", errNameLeavesTheDirectory
	}
	if !strings.HasPrefix(drop.URL, "/") || strings.HasPrefix(drop.URL, "//") {
		return "", errURLNotAPathOnTheServer
	}
	directory := receiver.expandHome(drop.Dir)
	if !filepath.IsAbs(directory) {
		return "", errDirectoryNotAbsolute
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeoutSeconds*time.Second)
	defer cancel()
	response, err := receiver.fetch(ctx, drop.URL)
	if err != nil {
		return "", fmt.Errorf("fetch the dropped file: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %d %s", errServerRefused, response.StatusCode, http.StatusText(response.StatusCode))
	}
	if err := os.MkdirAll(directory, dropDirectoryPermissions); err != nil {
		return "", fmt.Errorf("create the drop directory: %w", err)
	}
	path = filepath.Join(directory, drop.Name)
	if err := writeWhole(path, response.Body); err != nil {
		return "", err
	}
	return path, nil
}

func (receiver *Receiver) expandHome(directory string) string {
	if directory == homeShorthand {
		return receiver.homeDirectory
	}
	if rest, underHome := strings.CutPrefix(directory, homeShorthand+"/"); underHome && receiver.homeDirectory != "" {
		return filepath.Join(receiver.homeDirectory, rest)
	}
	return directory
}

func writeWhole(path string, content io.Reader) (err error) {
	partial, err := os.CreateTemp(filepath.Dir(path), ".partial-*")
	if err != nil {
		return fmt.Errorf("create the dropped file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = partial.Close()
			_ = os.Remove(partial.Name())
		}
	}()
	if _, err := io.Copy(partial, content); err != nil {
		return fmt.Errorf("write the dropped file: %w", err)
	}
	if err := partial.Chmod(droppedFilePermissions); err != nil {
		return fmt.Errorf("write the dropped file: %w", err)
	}
	if err := partial.Close(); err != nil {
		return fmt.Errorf("write the dropped file: %w", err)
	}
	if err := os.Rename(partial.Name(), path); err != nil {
		return fmt.Errorf("write the dropped file: %w", err)
	}
	return nil
}
