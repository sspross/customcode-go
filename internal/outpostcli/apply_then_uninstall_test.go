package outpostcli_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostconfig"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostupgrade"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	appliedSyncID  = "5f0c1d2e3a4b59687766554433221100"
	appliedTarHash = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
)

func configTar(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	for name, content := range files {
		header := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(content))}
		if err := archive.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func (fixture *uninstallFixture) applyConfigDir(t *testing.T, harnessKey string, files map[string]string) {
	t.Helper()
	packed := configTar(t, files)
	applier := outpostconfig.New(outpostconfig.Options{
		HomeDirectory: fixture.home,
		Fetch: func(context.Context, string) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(packed))}, nil
		},
	})
	result := applier.Apply(context.Background(), wire.Sync{SyncID: appliedSyncID, Harness: harnessKey, URL: wire.ConfigTarPath(appliedSyncID)})
	if !result.OK {
		t.Fatalf("the apply failed: %s", result.Error)
	}
}

func TestUninstallUndoesTheLinkOfARealApplyAndNamesTheSettingsKeysThatApplyMerged(t *testing.T) {
	fixture := &uninstallFixture{home: t.TempDir(), operatingOS: "linux", failingCalls: map[string]bool{}}
	t.Setenv("HOME", fixture.home)
	fixture.plant(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	fixture.plant(t, ".gemini/config/config.json", "agy state\n")
	fixture.plant(t, ".gemini/antigravity-cli/settings.json", `{"trustedWorkspaces": ["/srv/app"], "theme": "light"}`)

	fixture.applyConfigDir(t, "antigravity", map[string]string{
		"hash":                appliedTarHash,
		"AGENTS.md":           "mine\n",
		"rules/customcode.md": "words\n",
		"settings.json":       carriedSettings,
	})

	if info, err := os.Lstat(fixture.path(".gemini/config")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("after the apply .gemini/config is not a link: %v, %v", info, err)
	}
	fixture.assertContent(t, ".gemini/config/AGENTS.md", "mine\n")
	fixture.assertContent(t, ".gemini/config.pre-customcode/AGENTS.md", "from before customcode\n")
	mergedByTheApply := strings.Join([]string{
		`{`,
		`  "trustedWorkspaces": [`,
		`    "/srv/app"`,
		`  ],`,
		`  "theme": "dark",`,
		`  "statusLine": {`,
		`    "command": "~/.customcode/outpost/outpost statusline --harness antigravity"`,
		`  }`,
		`}`,
		``,
	}, "\n")
	fixture.assertContent(t, ".gemini/antigravity-cli/settings.json", mergedByTheApply)

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}

	wantLeft := []string{
		".customcode/antigravity/config.json",
		".gemini/antigravity-cli/settings.json",
		".gemini/config/AGENTS.md",
		".gemini/config/config.json",
	}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, wantLeft) {
		t.Errorf("files left:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(wantLeft, "\n  "))
	}
	if info, err := os.Lstat(fixture.path(".gemini/config")); err != nil || !info.IsDir() {
		t.Errorf(".gemini/config is not the directory that was renamed aside: %v, %v", info, err)
	}
	fixture.assertGone(t, ".gemini/config.pre-customcode")
	fixture.assertContent(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	fixture.assertContent(t, ".gemini/antigravity-cli/settings.json", mergedByTheApply)
	fixture.assertContent(t, ".customcode/antigravity/config.json", "agy state\n")
	want := strings.Join([]string{
		"Removed what customcode wrote into the Antigravity Config Dir ~/.customcode/antigravity. customcode did not write these, so they stayed:",
		"  ~/.customcode/antigravity/config.json",
		"Removed the link ~/.gemini/config.",
		"Put ~/.gemini/config.pre-customcode back as ~/.gemini/config.",
		"~/.gemini/antigravity-cli/settings.json keeps the keys customcode merged into it, because they cannot be told apart from your own edits: statusLine, theme",
		"Removed the systemd user service customcode-outpost.service; stopping it now. Lingering stays as it is.",
		"",
	}, "\n")
	if got := fixture.stdout.String(); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
}

func TestUninstallRemovesASettingsFileThatHoldsNothingButWhatTheApplyMerged(t *testing.T) {
	fixture := &uninstallFixture{home: t.TempDir(), operatingOS: "linux", failingCalls: map[string]bool{}}
	t.Setenv("HOME", fixture.home)

	fixture.applyConfigDir(t, "antigravity", map[string]string{
		"hash":                appliedTarHash,
		"rules/customcode.md": "words\n",
		"settings.json":       carriedSettings,
	})

	wantApplied := []string{
		".customcode/antigravity/.customcode-manifest.json",
		".customcode/antigravity/hash",
		".customcode/antigravity/rules/customcode.md",
		".customcode/antigravity/settings.json",
		".gemini/antigravity-cli/settings.json",
		".gemini/config",
	}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, wantApplied) {
		t.Fatalf("files after the apply:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(wantApplied, "\n  "))
	}

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}

	if got := fixture.remainingFiles(t); len(got) != 0 {
		t.Errorf("files left:\n  %s\nwant none", strings.Join(got, "\n  "))
	}
	fixture.assertGone(t, ".gemini", ".customcode")
	want := strings.Join([]string{
		"Removed the Antigravity Config Dir ~/.customcode/antigravity.",
		"Removed the link ~/.gemini/config.",
		"Removed ~/.gemini/antigravity-cli/settings.json: it held nothing but the keys customcode merged into it.",
		"Removed the systemd user service customcode-outpost.service; stopping it now. Lingering stays as it is.",
		"",
	}, "\n")
	if got := fixture.stdout.String(); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
}

func TestUninstallRemovesThePreviousBinaryAndTheUpgradeRecordAnUpgradeLeavesBesideTheBinary(t *testing.T) {
	fixture := &uninstallFixture{home: t.TempDir(), operatingOS: "linux", failingCalls: map[string]bool{}}
	t.Setenv("HOME", fixture.home)
	binary := outpostpath.Binary(fixture.home)
	leftByAnUpgrade := map[string]string{
		binary:                                 "the running build\n",
		binary + outpostupgrade.PreviousSuffix: "the build before the upgrade\n",
		filepath.Join(filepath.Dir(binary), outpostupgrade.StateFileName): `{"state":"failed","version":"1.5.0","sha256":"9f86","error":"the self-test failed"}`,
	}
	for path, content := range leftByAnUpgrade {
		relative, err := filepath.Rel(fixture.home, path)
		if err != nil {
			t.Fatal(err)
		}
		fixture.plant(t, filepath.ToSlash(relative), content)
	}
	wantPlanted := []string{".customcode/outpost/outpost", ".customcode/outpost/outpost.previous", ".customcode/outpost/upgrade.json"}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, wantPlanted) {
		t.Fatalf("files before the uninstall:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(wantPlanted, "\n  "))
	}

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}

	if got := fixture.remainingFiles(t); len(got) != 0 {
		t.Errorf("files left:\n  %s\nwant none", strings.Join(got, "\n  "))
	}
	fixture.assertGone(t, ".customcode")
}
