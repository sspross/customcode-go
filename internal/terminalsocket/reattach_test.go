package terminalsocket_test

import (
	"fmt"
	"testing"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/wire"
)

func (s stack) reconnect(machine fakeoutpost.Machine, terminals ...wire.HelloTerminal) *fakeoutpost.Outpost {
	s.t.Helper()
	return fakeoutpost.Connect(s.t, s.endpoint, machine, terminals...)
}

func TestADisconnectFlipsViewersToUnreachableAndAReconnectFlipsThemBackWithTheReplay(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	second := stack.view(place.terminalID)
	terminalID := uint32(place.terminalID)
	outpost.SendFrame(terminalID, []byte("before\r\n"))
	first.expectOutput("before\r\n")
	second.expectOutput("before\r\n")

	outpost.Disconnect()

	first.expectControl(unreachable)
	second.expectControl(unreachable)
	stack.view(place.terminalID).expectOutput("before\r\n")

	returned := stack.reconnect(place.machine, wire.HelloTerminal{TerminalID: terminalID, Alive: true})

	expectMessage(t, returned, wire.Attach{TerminalID: terminalID})
	expectMessage(t, returned, wire.Resume{TerminalID: terminalID})
	first.expectControl(reachable)
	second.expectControl(reachable)
	returned.SendFrame(terminalID, []byte("printed while away\r\n"))
	returned.Send(wire.AttachDone{TerminalID: terminalID})
	returned.SendFrame(terminalID, []byte("live\r\n"))
	first.expectOutput("printed while away\r\nlive\r\n")
	second.expectOutput("printed while away\r\nlive\r\n")
	first.typeInto("x")
	if got := returned.NextFrame(); got.TerminalID != terminalID || string(got.Payload) != "x" {
		t.Fatalf("the returned Outpost got the frame %#v; want the keystroke x for terminal %d", got, terminalID)
	}
}

func TestAnAnnouncedTerminalWhoseRowIsGoneOrBelongsToAnotherMachineIsKilled(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	elsewhere := stack.workplaceIn("vm", websiteDirectory)
	kept := uint32(place.terminalID)
	gone := uint32(stack.newTerminal(place.sessionID))
	goneAndEnded := uint32(stack.newTerminal(place.sessionID))
	stack.remove(fmt.Sprintf("/api/terminals/%d", gone))
	stack.remove(fmt.Sprintf("/api/terminals/%d", goneAndEnded))
	exitCode := 0

	outpost := stack.reconnect(place.machine,
		wire.HelloTerminal{TerminalID: gone, Alive: true},
		wire.HelloTerminal{TerminalID: goneAndEnded, ExitCode: &exitCode},
		wire.HelloTerminal{TerminalID: uint32(elsewhere.terminalID), Alive: true},
		wire.HelloTerminal{TerminalID: kept, Alive: true},
	)

	expectMessage(t, outpost, wire.Kill{TerminalID: gone})
	expectMessage(t, outpost, wire.Kill{TerminalID: uint32(elsewhere.terminalID)})
	expectMessage(t, outpost, wire.Attach{TerminalID: kept})
	expectMessage(t, outpost, wire.Resume{TerminalID: kept})
	outpost.SendFrame(uint32(elsewhere.terminalID), []byte("forged"))
	outpost.SendFrame(kept, []byte("held while the server was away\r\n"))
	stack.view(place.terminalID).expectOutput("held while the server was away\r\n")
	other := stack.connect(elsewhere.machine)
	stack.view(elsewhere.terminalID)
	expectSpawn(t, other, spawnOf(elsewhere.terminalID, defaultColumns, defaultRows))
}

func TestARememberedExitIsAppliedOnReconnect(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	terminalID := uint32(place.terminalID)
	outpost.Disconnect()
	viewer.expectControl(unreachable)
	exitCode := 3

	returned := stack.reconnect(place.machine, wire.HelloTerminal{TerminalID: terminalID, ExitCode: &exitCode})

	viewer.expectControl(reachable)
	viewer.expectControl(`{"type":"exit","exitCode":3}`)
	viewer.say(`{"type":"respawn"}`)
	expectSpawn(t, returned, spawnOf(place.terminalID, defaultColumns, defaultRows))
}

func TestAStartedTerminalTheReconnectDoesNotAnnounceIsEnded(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	outpost.Disconnect()
	viewer.expectControl(unreachable)

	returned := stack.reconnect(place.machine)

	viewer.expectControl(reachable)
	viewer.expectControl(`{"type":"exit","exitCode":null}`)
	viewer.say(`{"type":"respawn"}`)
	expectSpawn(t, returned, spawnOf(place.terminalID, defaultColumns, defaultRows))
	viewer.expectControl(respawned)
}

func TestANeverStartedTerminalNobodyWatchesStaysBoundAcrossAReconnect(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	left := stack.view(place.terminalID)
	left.expectControl(unreachable)
	left.close()

	outpost := stack.reconnect(place.machine)
	outpost.Send(wire.Pong{TS: []byte("0")})
	stack.waitUntilItsPongWasHandled(place.machine)
	outpost.Disconnect()
	stack.waitUntilMachine(place.machine, "is disconnected", func(listed listedMachine) bool { return !listed.Connected })
	waiting := stack.view(place.terminalID)
	waiting.expectControl(unreachable)
	returned := stack.reconnect(place.machine)

	expectSpawn(t, returned, spawnOf(place.terminalID, defaultColumns, defaultRows))
	waiting.expectControl(reachable)
	returned.SendFrame(uint32(place.terminalID), []byte("$ "))
	waiting.expectOutput("$ ")
}

func TestAPaneOpenedWhileTheMachineIsOfflineStartsWhenTheMachineConnects(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	waiting := stack.view(place.terminalID)
	waiting.expectControl(unreachable)

	outpost := stack.connect(place.machine)

	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))
	waiting.expectControl(reachable)
	outpost.Send(wire.SpawnResult{TerminalID: uint32(place.terminalID), OK: true})
	outpost.SendFrame(uint32(place.terminalID), []byte("$ "))
	waiting.expectOutput("$ ")
}
