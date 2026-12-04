package workspace_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/machinestate"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const helloReportedHash = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"

func TestWhatAHelloReportedIsKnownToTheFirstToSeeTheConnection(t *testing.T) {
	hub := outposthub.New()
	seenByTheFirstHook := make(chan machinestate.States, 1)
	hub.OnConnect(func(_ context.Context, connection *outposthub.Connection, _ wire.Hello) {
		seenByTheFirstHook <- workspace.ConfigStates(hub, connection)
	})
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	machine := fakeoutpost.Enroll(t, server, server.LogIn(t), "laptop")

	fakeoutpost.ConnectReporting(t, fakeoutpost.Listen(t, server), machine, wire.ConfigStates{
		"claude": {Hash: new(helloReportedHash)},
		"pi":     {Error: new("disk full")},
	})

	states := <-seenByTheFirstHook
	if !states.HasApplied(harness.ClaudeCode) || states.Verdict(harness.Pi) != machinestate.Failed {
		t.Fatalf("states = %+v; want Claude Code applied and Pi failed, as the hello said", states)
	}
}

func TestAConnectionThatIsNoLongerTheMachinesReportsNothing(t *testing.T) {
	hub := outposthub.New()
	connections := make(chan *outposthub.Connection, 2)
	hub.OnConnect(func(_ context.Context, connection *outposthub.Connection, _ wire.Hello) { connections <- connection })
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	machine := fakeoutpost.Enroll(t, server, server.LogIn(t), "laptop")
	endpoint := fakeoutpost.Listen(t, server)
	reported := wire.ConfigStates{"claude": {Hash: new(helloReportedHash)}}

	fakeoutpost.ConnectReporting(t, endpoint, machine, reported)
	superseded := <-connections
	fakeoutpost.ConnectReporting(t, endpoint, machine, reported)
	<-connections

	if states := workspace.ConfigStates(hub, superseded); len(states) != 0 {
		t.Fatalf("states of the superseded connection = %+v; want none", states)
	}
}
