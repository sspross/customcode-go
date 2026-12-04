package terminalsocket_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

func TestAShellSpawnedWhileItsMachineIsStillConnectingIsNotEndedAsUnannounced(t *testing.T) {
	hub := outposthub.New()
	connectHooksMayGoOn := make(chan struct{})
	hub.OnConnect(func(context.Context, *outposthub.Connection, wire.Hello) { <-connectHooksMayGoOn })
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	stack := stack{t: t, server: server, cookies: server.LogIn(t), endpoint: fakeoutpost.Listen(t, server)}
	place := stack.workplace()
	terminalID := uint32(place.terminalID)
	outpost := stack.connect(place.machine)
	viewer := stack.view(place.terminalID)
	expectSpawn(t, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))

	close(connectHooksMayGoOn)
	outpost.Send(wire.SpawnResult{TerminalID: terminalID, OK: true})
	outpost.Send(wire.Pong{TS: []byte("0")})
	stack.waitUntilItsPongWasHandled(place.machine)
	outpost.SendFrame(terminalID, []byte("README.md\r\n"))

	viewer.expectOutput("README.md\r\n")
	viewer.typeInto("x")
	if got := outpost.NextFrame(); string(got.Payload) != "x" {
		t.Fatalf("the Outpost got %q; want the key typed into the shell that still runs", got.Payload)
	}
}
