package upgradefreeze_test

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/upgradefreeze"
)

const fixtureSHA256 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

var frozenFileSHA256 = map[string]string{
	"config.json":          "2a6a2ae2a4a013509b6e7e72c21da7373a0e942a5f2d64e1e2b869748c2e5ef1",
	"hello.json":           "c5aafd2c3d826a9a3c947fe7fd18eba8a09b96198d117ddeea289f63a7c264b9",
	"hello_ok.json":        "66f04055c75120dee305fa0a22be32c46df12194341805398ab4c79a1669f857",
	"pending_upgrade.json": "b5af483e645431059cb10a4d98f95dde49d05da528bb26c06aa97867100be6b6",
	"upgrade.json":         "6c14e60e59328af1238ff8c77552329e5e62d9e7f022722542da5fc25bda4976",
	"upgrade_failed.json":  "a6addd48f47ea10263d9de140941738f3a9c7709089939628cda26832dae5e20",
}

func hexSHA256(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func TestNoFrozenFileWasEditedAddedOrRemoved(t *testing.T) {
	names := upgradefreeze.FileNames(t)
	if want := slices.Sorted(maps.Keys(frozenFileSHA256)); !slices.Equal(names, want) {
		upgradefreeze.Violated(t, "the frozen files are %v, want %v", names, want)
	}
	for _, name := range names {
		if got := hexSHA256(upgradefreeze.File(t, name)); got != frozenFileSHA256[name] {
			upgradefreeze.Violated(t, "frozen/%s was edited: its SHA-256 is %s, want %s", name, got, frozenFileSHA256[name])
		}
	}
}

func TestTheArchitecturePageNamesEveryFrozenPart(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(upgradefreeze.Document)))
	if err != nil {
		t.Fatalf("read %s: %v", upgradefreeze.Document, err)
	}
	named := []string{
		"## Frozen for good",
		"`/ws/outpost/`",
		"`credential`",
		"`hello_ok`",
		"`4401`",
		"`4409`",
		"`upgrade`",
		"`upgrade_failed`",
		"`Authorization: Bearer <credential>`",
		"`/outpost/bin/<os>-<arch>`",
		"`outpost self-test`",
		"`outpost.previous`",
		"`upgrade.json`",
		"`~/.customcode/outpost/config.json`",
		"`internal/upgradefreeze`",
	}
	for _, name := range upgradefreeze.FileNames(t) {
		named = append(named, "`"+name+"`")
	}
	for _, text := range named {
		if !strings.Contains(string(page), text) {
			t.Errorf("%s does not name %s", upgradefreeze.Document, text)
		}
	}
}
