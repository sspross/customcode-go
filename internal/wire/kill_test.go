package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestKillGolden(t *testing.T) {
	assertGolden(t, wire.Kill{TerminalID: 7})
}
