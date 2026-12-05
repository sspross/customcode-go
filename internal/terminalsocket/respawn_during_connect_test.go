package terminalsocket_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

const exitedWithoutACode = `{"type":"exit","exitCode":null}`

func TestARespawnWhileItsMachineIsStillReconnectingStartsAShellInPlaceOfTheOneTheMachineLost(t *testing.T) {
	hub := outposthub.New()
	var holdsConnectHooks atomic.Bool
	connectHooksMayGoOn := make(chan struct{})
	hub.OnConnect(func(context.Context, *outposthub.Connection, wire.Hello) {
		if holdsConnectHooks.Load() {
			<-connectHooksMayGoOn
		}
	})
	stack := newStackOn(t, hub)
	place := stack.workplace()
	outpost, first := stack.started(place)
	outpost.Disconnect()
	first.expectControl(unreachable)

	holdsConnectHooks.Store(true)
	t.Cleanup(func() {
		if holdsConnectHooks.CompareAndSwap(true, false) {
			close(connectHooksMayGoOn)
		}
	})
	returned := stack.reconnect(place.machine)
	opened := stack.view(place.terminalID)
	opened.expectControl(unreachable)
	opened.expectControl(reachable)
	opened.expectControl(exitedWithoutACode)
	opened.say(`{"type": "respawn"}`)

	opened.expectControl(respawned)
	expectSpawn(t, returned, spawnOf(place.terminalID, defaultColumns, defaultRows))

	holdsConnectHooks.Store(false)
	close(connectHooksMayGoOn)
	terminalID := uint32(place.terminalID)
	returned.Send(wire.SpawnResult{TerminalID: terminalID, OK: true})
	returned.Send(wire.Pong{TS: []byte("0")})
	stack.WaitUntilAPongWasHandled(place.machine)
	returned.SendFrame(terminalID, []byte("upgraded\r\n"))
	opened.expectOutput("upgraded\r\n")
}
