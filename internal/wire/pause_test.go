package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestPauseGolden(t *testing.T) {
	assertGolden(t, wire.Pause{TerminalID: 7})
}
