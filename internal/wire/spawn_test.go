package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestSpawnGolden(t *testing.T) {
	assertGolden(t, wire.Spawn{
		TerminalID:      7,
		Dir:             "~/code/app",
		Env:             map[string]string{"CUSTOMCODE_URL": "__ACTIVE_ENDPOINT__", "TERM": "xterm-256color"},
		Cols:            80,
		Rows:            24,
		ScrollbackBytes: 1000000,
	})
}
