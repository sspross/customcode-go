package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestResizeGolden(t *testing.T) {
	assertGolden(t, wire.Resize{TerminalID: 7, Cols: 132, Rows: 43})
}
