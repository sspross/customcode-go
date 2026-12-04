package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestDropResultGolden(t *testing.T) {
	assertGolden(t, wire.DropResult{
		DropID:     "0f3c9a1b2d4e5f60718293a4b5c6d7e8",
		TerminalID: 7,
		OK:         true,
		Path:       "/tmp/customcode-drops/20260102-030405-a1b2c3-shot.png",
	})
}
