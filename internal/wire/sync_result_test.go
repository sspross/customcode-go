package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestSyncResultGolden(t *testing.T) {
	assertGolden(t, wire.SyncResult{SyncID: "5f0c1d2e3a4b59687766554433221100", Harness: "pi", OK: false, Error: "the tar holds a member outside the Config Dir"})
}

func TestASuccessfulSyncResultCarriesNoError(t *testing.T) {
	encoded, err := wire.Encode(wire.SyncResult{SyncID: "5f0c", Harness: "claude", OK: true})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if want := `{"type":"sync_result","sync_id":"5f0c","harness":"claude","ok":true}`; string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
}
