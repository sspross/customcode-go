package outpostupgrade

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	PreviousSuffix = ".previous"
	StateFileName  = "upgrade.json"
	downloadSuffix = ".upgrade"

	statePending = "pending"
	stateFailed  = "failed"
)

type state struct {
	State                string `json:"state"`
	Version              string `json:"version"`
	SHA256               string `json:"sha256"`
	Error                string `json:"error,omitempty"`
	SwappedAtUnixSeconds int64  `json:"swapped_at_unix_seconds,omitempty"`
}

func statePath(binaryPath string) string {
	return filepath.Join(filepath.Dir(binaryPath), StateFileName)
}

func readState(binaryPath string) (state, bool) {
	content, err := os.ReadFile(statePath(binaryPath))
	if err != nil {
		return state{}, false
	}
	var read state
	if err := json.Unmarshal(content, &read); err != nil {
		return state{}, false
	}
	return read, read.State == statePending || read.State == stateFailed
}

func writeState(binaryPath string, written state) error {
	content, err := json.Marshal(written)
	if err != nil {
		return err
	}
	path := statePath(binaryPath)
	beside := path + ".new"
	if err := os.WriteFile(beside, append(content, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(beside, path)
}

func clearState(binaryPath string) error {
	if err := os.Remove(statePath(binaryPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
