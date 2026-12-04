package terminalsocket_test

import (
	"fmt"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestAResizeIsClampedAndForwarded(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	terminalID := uint32(place.terminalID)

	viewer.say(`{"type":"resize","cols":132,"rows":43}`)
	viewer.say(`{"type":"resize","cols":0,"rows":-5}`)
	viewer.say(`{"type":"resize","cols":70000,"rows":1e12}`)

	expectMessage(t, outpost, wire.Resize{TerminalID: terminalID, Cols: 132, Rows: 43})
	expectMessage(t, outpost, wire.Resize{TerminalID: terminalID, Cols: 1, Rows: 1})
	expectMessage(t, outpost, wire.Resize{TerminalID: terminalID, Cols: 65535, Rows: 65535})
}

func TestWhatIsNotAResizeOrRespawnIsIgnoredAndTheSocketKeepsServing(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)

	for _, ignored := range []string{
		"not json", `["resize"]`, `{"type":"shutdown"}`, `{"cols":10,"rows":10}`,
		`{"type":"resize","cols":10}`, `{"type":"resize","cols":"wide","rows":10}`, `{"type":"respawn"}`,
	} {
		viewer.say(ignored)
	}
	viewer.say(`{"type":"resize","cols":10,"rows":10}`)

	expectMessage(t, outpost, wire.Resize{TerminalID: uint32(place.terminalID), Cols: 10, Rows: 10})
}

func TestAnExitReachesEveryViewerAndARespawnUsesTheLastReportedSize(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	second := stack.view(place.terminalID)
	terminalID := uint32(place.terminalID)
	first.say(`{"type":"resize","cols":132,"rows":43}`)
	expectMessage(t, outpost, wire.Resize{TerminalID: terminalID, Cols: 132, Rows: 43})
	outpost.SendFrame(terminalID, []byte("logout\r\n"))
	exitCode := 0

	outpost.Send(wire.Exit{TerminalID: terminalID, ExitCode: &exitCode})

	for _, viewer := range []*viewer{first, second} {
		viewer.expectOutput("logout\r\n")
		viewer.expectControl(exitedWithZero)
	}
	stack.view(place.terminalID).expectOutput("logout\r\n")

	second.say(`{"type":"respawn"}`)

	expectSpawn(t, outpost, spawnOf(place.terminalID, 132, 43))
	first.expectControl(respawned)
	second.expectControl(respawned)
	outpost.Send(wire.SpawnResult{TerminalID: terminalID, OK: true})
	outpost.SendFrame(terminalID, []byte("$ "))
	first.expectOutput("$ ")
	stack.view(place.terminalID).expectOutput("$ ")
}

func TestAShellKilledByASignalExitsWithNoCode(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)

	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID)})

	viewer.expectControl(`{"type":"exit","exitCode":null}`)
	stack.view(place.terminalID).expectControl(`{"type":"exit","exitCode":null}`)
}

func TestAFailedSpawnShowsTheRealErrorAndStaysRespawnable(t *testing.T) {
	const refused = `{"type":"spawn_error","error":"no such directory: ~/website"}`
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connect(place.machine)
	viewer := stack.view(place.terminalID)
	terminalID := uint32(place.terminalID)
	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))

	outpost.Send(wire.SpawnResult{TerminalID: terminalID, OK: false, Error: "no such directory: ~/website"})

	viewer.expectControl(refused)
	stack.view(place.terminalID).expectControl(refused)

	viewer.say(`{"type":"respawn"}`)

	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))
	viewer.expectControl(respawned)
	outpost.Send(wire.SpawnResult{TerminalID: terminalID, OK: true})
	outpost.SendFrame(terminalID, []byte("$ "))
	viewer.expectOutput("$ ")
}

func TestAViewerOfATerminalWhoseMachineIsOfflineSeesUnreachableAndTheNextViewerStartsIt(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	waiting := stack.view(place.terminalID)

	waiting.expectControl(unreachable)
	outpost := stack.connect(place.machine)
	stack.view(place.terminalID)
	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))
	waiting.expectControl(reachable)
}

func TestOutputAndExitsOfAnotherMachineNeverReachATerminal(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	terminalID := uint32(place.terminalID)
	otherMachine := stack.workplaceIn("vm", websiteDirectory).machine
	other := stack.connect(otherMachine)

	other.SendFrame(terminalID, []byte("forged"))
	other.Send(wire.Exit{TerminalID: terminalID})
	other.Send(wire.SpawnResult{TerminalID: terminalID, OK: false, Error: "forged"})
	other.Send(wire.Pong{TS: []byte("0")})
	stack.waitUntilItsPongWasHandled(otherMachine)
	outpost.SendFrame(terminalID, []byte("real"))

	viewer.expectOutput("real")
	stack.view(place.terminalID).expectOutput("real")
}

func TestDeletingTheTerminalKillsTheShellAndTellsEveryViewer(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	second := stack.view(place.terminalID)

	stack.remove(fmt.Sprintf("/api/terminals/%d", place.terminalID))

	expectMessage(t, outpost, wire.Kill{TerminalID: uint32(place.terminalID)})
	first.expectControl(`{"type":"exit","exitCode":null}`)
	second.expectControl(`{"type":"exit","exitCode":null}`)
	if refused := stack.dial(terminalPath(place.terminalID), originOfTheServer, stack.cookies); refused.err == nil || refused.status != 404 {
		t.Fatalf("a viewer of the deleted terminal: status = %d, err = %v; want a refused handshake with 404", refused.status, refused.err)
	}
}

func TestDeletingTheProjectKillsEveryShellOfIt(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	secondTerminalID := stack.newTerminal(place.sessionID)
	second := stack.view(secondTerminalID)
	expectSpawn(t, outpost, spawnOf(secondTerminalID, defaultColumns, defaultRows))

	stack.remove(fmt.Sprintf("/api/projects/%d", place.projectID))

	expectMessage(t, outpost, wire.Kill{TerminalID: uint32(place.terminalID)})
	expectMessage(t, outpost, wire.Kill{TerminalID: uint32(secondTerminalID)})
	first.expectControl(`{"type":"exit","exitCode":null}`)
	second.expectControl(`{"type":"exit","exitCode":null}`)
}

func TestAnEndedShellIsNotKilledWhenItsTerminalIsDeleted(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	exitCode := 0
	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID), ExitCode: &exitCode})
	viewer.expectControl(exitedWithZero)
	secondTerminalID := stack.newTerminal(place.sessionID)

	stack.remove(fmt.Sprintf("/api/terminals/%d", place.terminalID))

	viewer.expectControl(exitedWithZero)
	stack.view(secondTerminalID)
	expectSpawn(t, outpost, spawnOf(secondTerminalID, defaultColumns, defaultRows))
}
