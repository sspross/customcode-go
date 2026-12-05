package outpost

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	ConfigPathEnvVar       = "CUSTOMCODE_OUTPOST_CONFIG"
	DefaultConfigPathTilde = "~/.customcode/outpost/config.json"
	othersPermissionBits   = 0o077
)

var (
	ErrNoEndpoints      = errors.New("no endpoints configured")
	ErrNoCredential     = errors.New("no credential configured")
	ErrConfigNotPrivate = errors.New("config file is accessible to other users; set its mode to 0600")
	errNoHomeDirectory  = errors.New("the config path needs a home directory and none is known")
)

type Config struct {
	Endpoints  []string `json:"endpoints"`
	Credential string   `json:"credential"`
}

func ConfigPath(getenv func(string) string, homeDirectory string) (string, error) {
	path := getenv(ConfigPathEnvVar)
	if path == "" {
		path = DefaultConfigPathTilde
	}
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	if homeDirectory == "" {
		return "", errNoHomeDirectory
	}
	return filepath.Join(homeDirectory, strings.TrimPrefix(path, "~")), nil
}

func LoadConfig(path string) (Config, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Config{}, fmt.Errorf("outpost config: %w", err)
	}
	if info.Mode().Perm()&othersPermissionBits != 0 {
		return Config{}, fmt.Errorf("outpost config %s (mode %04o): %w", path, info.Mode().Perm(), ErrConfigNotPrivate)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("outpost config: %w", err)
	}
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return Config{}, fmt.Errorf("outpost config %s: %w", path, err)
	}
	if len(config.Endpoints) == 0 {
		return Config{}, fmt.Errorf("outpost config %s: %w", path, ErrNoEndpoints)
	}
	if config.Credential == "" {
		return Config{}, fmt.Errorf("outpost config %s: %w", path, ErrNoCredential)
	}
	return config, nil
}
