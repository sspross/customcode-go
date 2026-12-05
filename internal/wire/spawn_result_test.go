package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestSpawnResultGolden(t *testing.T) {
	assertGolden(t, wire.SpawnResult{TerminalID: 7, OK: false, Error: "no such directory: ~/code/app"})
}

func TestSpawnResultOfASuccessCarriesNoError(t *testing.T) {
	encoded, err := wire.Encode(wire.SpawnResult{TerminalID: 7, OK: true})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if want := `{"type":"spawn_result","terminal_id":7,"ok":true}`; string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
	decoded, err := wire.Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if want := (wire.SpawnResult{TerminalID: 7, OK: true}); decoded != want {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
}
