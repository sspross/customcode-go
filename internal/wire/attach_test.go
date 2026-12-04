package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestAttachGolden(t *testing.T) {
	assertGolden(t, wire.Attach{TerminalID: 7})
}
