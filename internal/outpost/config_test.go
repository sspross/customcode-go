package outpost_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
)

func writeConfigFile(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigReadsEndpointsInOrderAndTheCredential(t *testing.T) {
	path := writeConfigFile(t, `{"endpoints":["https://customcode.example.com","http://server.example:8000"],"credential":"secret-credential"}`, 0o600)

	config, err := outpost.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	want := outpost.Config{
		Endpoints:  []string{"https://customcode.example.com", "http://server.example:8000"},
		Credential: "secret-credential",
	}
	if !reflect.DeepEqual(config, want) {
		t.Fatalf("got %+v, want %+v", config, want)
	}
}

func TestLoadConfigRefusesAnEmptyEndpointList(t *testing.T) {
	path := writeConfigFile(t, `{"endpoints":[],"credential":"secret-credential"}`, 0o600)

	_, err := outpost.LoadConfig(path)
	if !errors.Is(err, outpost.ErrNoEndpoints) {
		t.Fatalf("got %v, want ErrNoEndpoints", err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("the error %q does not name the file", err)
	}
}

func TestLoadConfigRefusesAMissingCredential(t *testing.T) {
	path := writeConfigFile(t, `{"endpoints":["https://customcode.example.com"]}`, 0o600)

	if _, err := outpost.LoadConfig(path); !errors.Is(err, outpost.ErrNoCredential) {
		t.Fatalf("got %v, want ErrNoCredential", err)
	}
}

func TestLoadConfigRefusesAFileOthersCanRead(t *testing.T) {
	for _, mode := range []os.FileMode{0o644, 0o640, 0o604} {
		path := writeConfigFile(t, `{"endpoints":["https://customcode.example.com"],"credential":"secret-credential"}`, mode)

		if _, err := outpost.LoadConfig(path); !errors.Is(err, outpost.ErrConfigNotPrivate) {
			t.Errorf("mode %o: got %v, want ErrConfigNotPrivate", mode, err)
		}
	}
}

func TestLoadConfigReportsAMissingFileAndBrokenJSON(t *testing.T) {
	if _, err := outpost.LoadConfig(filepath.Join(t.TempDir(), "absent.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: got %v", err)
	}
	if _, err := outpost.LoadConfig(writeConfigFile(t, `{"endpoints":`, 0o600)); err == nil {
		t.Error("broken JSON was accepted")
	}
}

func TestConfigPathPrefersTheEnvironmentOverride(t *testing.T) {
	environment := map[string]string{"CUSTOMCODE_OUTPOST_CONFIG": "/srv/outpost/config.json"}

	path, err := outpost.ConfigPath(func(name string) string { return environment[name] }, "/home/user")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/srv/outpost/config.json" {
		t.Fatalf("got %q", path)
	}
}

func TestConfigPathDefaultsToTheOutpostDirectoryUnderHome(t *testing.T) {
	path, err := outpost.ConfigPath(func(string) string { return "" }, "/home/user")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/home/user/.customcode/outpost/config.json" {
		t.Fatalf("got %q", path)
	}
}

func TestConfigPathExpandsATildeInTheOverride(t *testing.T) {
	path, err := outpost.ConfigPath(func(string) string { return "~/elsewhere/config.json" }, "/home/user")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/home/user/elsewhere/config.json" {
		t.Fatalf("got %q", path)
	}
}

func TestConfigPathNeedsAHomeDirectoryOnlyWhenThePathUsesIt(t *testing.T) {
	if _, err := outpost.ConfigPath(func(string) string { return "" }, ""); err == nil {
		t.Error("the default path was resolved without a home directory")
	}
	path, err := outpost.ConfigPath(func(string) string { return "/srv/config.json" }, "")
	if err != nil || path != "/srv/config.json" {
		t.Errorf("got %q, %v", path, err)
	}
}
