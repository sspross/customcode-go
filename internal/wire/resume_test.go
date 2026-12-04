package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestResumeGolden(t *testing.T) {
	assertGolden(t, wire.Resume{TerminalID: 7})
}
