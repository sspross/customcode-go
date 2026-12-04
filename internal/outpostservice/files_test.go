package outpostservice_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostservice"
)

func goldenFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestTheSystemdUnitMatchesItsGoldenFile(t *testing.T) {
	if got, want := outpostservice.SystemdUnit(), goldenFile(t, "customcode-outpost.service"); got != want {
		t.Errorf("unit:\n%s\nwant:\n%s", got, want)
	}
}

func TestTheLaunchAgentMatchesItsGoldenFileAndEscapesTheHomeDirectory(t *testing.T) {
	if got, want := outpostservice.LaunchAgent("/Users/dev/R&D"), goldenFile(t, "com.customcode.outpost.plist"); got != want {
		t.Errorf("plist:\n%s\nwant:\n%s", got, want)
	}
}

func TestTheServiceFilesLiveWhereTheSupervisorsLookForThem(t *testing.T) {
	if got, want := outpostservice.SystemdUnitPath("/home/dev"), "/home/dev/.config/systemd/user/customcode-outpost.service"; got != want {
		t.Errorf("SystemdUnitPath = %q, want %q", got, want)
	}
	if got, want := outpostservice.LaunchAgentPath("/Users/dev"), "/Users/dev/Library/LaunchAgents/com.customcode.outpost.plist"; got != want {
		t.Errorf("LaunchAgentPath = %q, want %q", got, want)
	}
	if got, want := outpostservice.LogPath("/Users/dev"), "/Users/dev/.customcode/outpost/outpost.log"; got != want {
		t.Errorf("LogPath = %q, want %q", got, want)
	}
	if got, want := outpostservice.ForegroundCommand, "~/.customcode/outpost/outpost run"; got != want {
		t.Errorf("ForegroundCommand = %q, want %q", got, want)
	}
}
