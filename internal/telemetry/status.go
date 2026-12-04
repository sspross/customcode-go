package telemetry

import (
	"context"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		live := snapshotsOf(dependencies.TerminalTokens)
		return func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			for terminalID, held := range live.all() {
				status.Terminals[strconv.Itoa(terminalID)] = slotsOf(held)
			}
			return nil
		}
	})
}

func slotsOf(held snapshot) api.TerminalTelemetryOut {
	telemetry := held.telemetry
	if held.agent == harness.Antigravity.Key {
		return api.TerminalTelemetryOut{Antigravity: &telemetry}
	}
	return api.TerminalTelemetryOut{Claude: &telemetry}
}
