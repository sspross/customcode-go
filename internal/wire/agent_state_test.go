package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestAgentStateGolden(t *testing.T) {
	assertGolden(t, wire.AgentState{TerminalID: 7, State: "working"})
}
