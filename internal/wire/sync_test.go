package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestSyncGolden(t *testing.T) {
	assertGolden(t, wire.Sync{SyncID: "5f0c1d2e3a4b59687766554433221100", Harness: "claude", URL: "/outpost/config/5f0c1d2e3a4b59687766554433221100.tar"})
}

func TestTheConfigTarPathIsTheOneASyncNames(t *testing.T) {
	if got, want := wire.ConfigTarPath("5f0c"), "/outpost/config/5f0c.tar"; got != want {
		t.Fatalf("ConfigTarPath = %q; want %q", got, want)
	}
	if got, want := wire.ConfigTarPattern, "/outpost/config/{sync_tar}"; got != want {
		t.Fatalf("ConfigTarPattern = %q; want %q", got, want)
	}
}

func TestOnlyATarSegmentNamesASync(t *testing.T) {
	cases := map[string]struct {
		syncID      string
		isConfigTar bool
	}{
		"5f0c.tar": {"5f0c", true},
		"5f0c":     {"5f0c", false},
		".tar":     {"", false},
		"5f0c.zip": {"5f0c.zip", false},
	}
	for segment, want := range cases {
		syncID, isConfigTar := wire.SyncIDOfConfigTar(segment)
		if isConfigTar != want.isConfigTar || (isConfigTar && syncID != want.syncID) {
			t.Errorf("SyncIDOfConfigTar(%q) = %q, %v; want %q, %v", segment, syncID, isConfigTar, want.syncID, want.isConfigTar)
		}
	}
}
