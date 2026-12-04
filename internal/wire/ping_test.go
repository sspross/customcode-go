package wire_test

import (
	"encoding/json"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestPingGolden(t *testing.T) {
	assertGolden(t, wire.Ping{TS: json.RawMessage(`81234.56789012345`)})
}
