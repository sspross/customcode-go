package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestToolsGolden(t *testing.T) {
	assertGolden(t, wire.Tools{Claude: new("2.1.0 (Claude Code)"), Codex: new("codex-cli 0.40.0"), GH: new("gh version 2.60.0")})
}
