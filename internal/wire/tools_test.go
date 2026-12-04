package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestToolsGolden(t *testing.T) {
	assertGolden(t, wire.Tools{
		Claude: new("2.1.0 (Claude Code)"), Codex: new("codex-cli 0.40.0"), GH: new("gh version 2.60.0"),
		Config: wire.ConfigStates{
			"claude": {Hash: new("309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c")},
			"pi":     {Error: new("the tar holds a member outside the Config Dir")},
		},
	})
}

func TestToolsWithoutConfigStatesCarryNoConfigField(t *testing.T) {
	encoded, err := wire.Encode(wire.Tools{})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if want := `{"type":"tools","claude":null,"pi":null,"opencode":null,"codex":null,"agy":null,"gh":null}`; string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
}
