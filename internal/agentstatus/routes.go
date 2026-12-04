package agentstatus

import (
	"context"

	"github.com/sspross/customcode-go/internal/agentstate"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

func init() {
	httpserver.Register(func(_ *httpserver.Routes, dependencies httpserver.Dependencies) {
		live := storeOf(dependencies.Hub)
		outposthub.Handle(dependencies.Hub, func(_ context.Context, connection *outposthub.Connection, report wire.AgentState) error {
			if shown, known := shownOnTheWire(report.State); known {
				live.show(connection, report.TerminalID, shown)
			}
			return nil
		})
		dependencies.Hub.OnDisconnect(live.clearReportsOver)
	})
}

func shownOnTheWire(state string) (shown agentstate.Shown, known bool) {
	switch shown = agentstate.Shown(state); shown {
	case agentstate.None, agentstate.Idle, agentstate.Working, agentstate.Blocked:
		return shown, true
	}
	return agentstate.None, false
}
