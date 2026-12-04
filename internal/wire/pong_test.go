package wire_test

import (
	"encoding/json"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestPongGolden(t *testing.T) {
	assertGolden(t, wire.Pong{TS: json.RawMessage(`81234.56789012345`)})
}

func TestPongEchoesThePingTimestampByteForByte(t *testing.T) {
	for _, ts := range []string{`1e3`, `18446744073709551615`, `0.1000`, `"opaque"`} {
		decoded, err := wire.Decode([]byte(`{"type":"ping","ts":` + ts + `}`))
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		encoded, err := wire.Encode(wire.Pong{TS: decoded.(wire.Ping).TS})
		if err != nil {
			t.Fatalf("Encode: %v", err)
		}
		if want := `{"type":"pong","ts":` + ts + `}`; string(encoded) != want {
			t.Errorf("encoded = %s, want %s", encoded, want)
		}
	}
}
