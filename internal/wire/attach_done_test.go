package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestAttachDoneGolden(t *testing.T) {
	assertGolden(t, wire.AttachDone{TerminalID: 7})
}
