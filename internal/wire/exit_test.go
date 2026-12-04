package wire_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestExitGolden(t *testing.T) {
	assertGolden(t, wire.Exit{TerminalID: 7, ExitCode: new(0)})
}

func TestExitOfAChildKilledByASignalCarriesANullExitCode(t *testing.T) {
	encoded, err := wire.Encode(wire.Exit{TerminalID: 7})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if want := `{"type":"exit","terminal_id":7,"exit_code":null}`; string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
	decoded, err := wire.Decode(encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if want := (wire.Exit{TerminalID: 7}); !reflect.DeepEqual(decoded, want) {
		t.Errorf("decoded = %#v, want %#v", decoded, want)
	}
}
