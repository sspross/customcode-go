package upgradefreeze_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/upgradefreeze"
)

func buildThisOutpost(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "outpost.upgrade")
	if output, err := exec.Command("go", "build", "-o", path, "../../cmd/outpost").CombinedOutput(); err != nil {
		t.Fatalf("build the Outpost: %v\n%s", err, output)
	}
	return path
}

func TestThisBuildPassesTheSelfTestAnOlderOutpostRunsBeforeItSwaps(t *testing.T) {
	downloaded := buildThisOutpost(t)
	selfTest := exec.Command(downloaded, "self-test")
	selfTest.Dir = t.TempDir()
	selfTest.Env = []string{"PATH=" + os.Getenv("PATH")}

	output, err := selfTest.CombinedOutput()

	if err != nil {
		upgradefreeze.Violated(t, "`<download> self-test` did not exit with code 0, so no older Outpost would swap this build in: %v\n%s", err, output)
	}
}

func TestThisBuildReadsTheConfigAnOlderOutpostLeftAtTheFrozenPath(t *testing.T) {
	homeDirectory := t.TempDir()
	path, err := outpost.ConfigPath(func(string) string { return "" }, homeDirectory)
	if want := filepath.Join(homeDirectory, ".customcode", "outpost", "config.json"); err != nil || path != want {
		upgradefreeze.Violated(t, "the config is read from %q (%v), want %q", path, err, want)
	}
	if got, want := outpostpath.Binary(homeDirectory), filepath.Join(homeDirectory, ".customcode", "outpost", "outpost"); got != want {
		upgradefreeze.Violated(t, "the installed Outpost is %q, want %q", got, want)
	}
	left := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(left, upgradefreeze.File(t, "config.json"), 0o600); err != nil {
		t.Fatal(err)
	}

	config, err := outpost.LoadConfig(left)

	if err != nil || !slices.Equal(config.Endpoints, []string{"https://customcode.example.com"}) || config.Credential != "credential-of-laptop" {
		upgradefreeze.Violated(t, "the frozen config.json reads as %#v (%v)", config, err)
	}
}
