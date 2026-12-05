package terminalsocket_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestTheFirstViewerSpawnsAndKeysAndOutputCrossTheSocket(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)

	viewer.typeInto("ls\r")
	outpost.SendFrame(uint32(place.terminalID), []byte("README.md\r\n"))

	if got := outpost.NextFrame(); got.TerminalID != uint32(place.terminalID) || string(got.Payload) != "ls\r" {
		t.Fatalf("the Outpost got the frame %+v; want %q for terminal %d", got, "ls\r", place.terminalID)
	}
	viewer.expectOutput("README.md\r\n")
}

func TestASecondViewerDoesNotSpawnAgainAndBothMirror(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	second := stack.view(place.terminalID)

	second.say(`{"type":"resize","cols":100,"rows":30}`)
	expectMessage(t, outpost, wire.Resize{TerminalID: uint32(place.terminalID), Cols: 100, Rows: 30})
	for _, typing := range []struct {
		viewer *viewer
		keys   string
	}{{first, "a"}, {second, "b"}} {
		typing.viewer.typeInto(typing.keys)
		if got := outpost.NextFrame(); string(got.Payload) != typing.keys {
			t.Fatalf("the Outpost got %q; want %q", got.Payload, typing.keys)
		}
	}
	outpost.SendFrame(uint32(place.terminalID), []byte("ab"))

	first.expectOutput("ab")
	second.expectOutput("ab")
}
