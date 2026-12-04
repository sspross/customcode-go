package workspace

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

type liveMachineState struct {
	connected       bool
	rttMilliseconds *float64
	tools           *api.ToolsOut
}

func (h handlers) liveState(machineID int) liveMachineState {
	if h.hub == nil {
		return liveMachineState{}
	}
	connection, connected := h.hub.Connection(machineID)
	if !connected {
		return liveMachineState{}
	}
	live := liveMachineState{connected: true, tools: machineReportsOf(h.hub).reportedOver(connection)}
	if measured, hasRTT := connection.RTTMilliseconds(); hasRTT {
		live.rttMilliseconds = &measured
	}
	return live
}

func (h handlers) overlayLiveState(machine *api.MachineOut, holdsAnOutdatedEndpointList bool) {
	live := h.liveState(machine.ID)
	machine.Connected, machine.RttMs, machine.Tools = live.connected, live.rttMilliseconds, live.tools
	machine.Outpost.ReenrollNeeded = reenrollNeeded(live.connected, holdsAnOutdatedEndpointList)
}

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		spine := handlers{store: dependencies.Store, url: dependencies.URL, hub: dependencies.Hub, outpostEndpoints: dependencies.OutpostEndpoints()}
		return func(ctx context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			machines, err := spine.machines(ctx)
			if err != nil {
				return fmt.Errorf("machines of the status poll: %w", err)
			}
			outdated, err := machinesHoldingAnOutdatedEndpointList(ctx, dependencies.Store.DB(), spine.outpostEndpoints)
			if err != nil {
				return fmt.Errorf("machines of the status poll: %w", err)
			}
			for _, machine := range machines {
				live := spine.liveState(machine.ID)
				machine.Outpost.ReenrollNeeded = reenrollNeeded(live.connected, outdated[machine.ID])
				status.Machines[strconv.Itoa(machine.ID)] = api.MachineStatusOut{
					Connected: live.connected,
					RttMs:     live.rttMilliseconds,
					Outpost:   machine.Outpost,
					Tools:     live.tools,
				}
			}
			return nil
		}
	})
}
