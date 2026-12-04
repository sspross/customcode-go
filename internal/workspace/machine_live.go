package workspace

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func (h handlers) liveState(machineID int) (connected bool, rttMilliseconds *float64) {
	if h.hub == nil {
		return false, nil
	}
	connection, connected := h.hub.Connection(machineID)
	if !connected {
		return false, nil
	}
	if measured, hasRTT := connection.RTTMilliseconds(); hasRTT {
		rttMilliseconds = &measured
	}
	return true, rttMilliseconds
}

func (h handlers) overlayLiveState(machine *api.MachineOut) {
	machine.Connected, machine.RttMs = h.liveState(machine.ID)
}

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		spine := handlers{store: dependencies.Store, url: dependencies.URL, hub: dependencies.Hub}
		return func(ctx context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			machines, err := spine.machines(ctx)
			if err != nil {
				return fmt.Errorf("machines of the status poll: %w", err)
			}
			for _, machine := range machines {
				connected, rttMilliseconds := spine.liveState(machine.ID)
				status.Machines[strconv.Itoa(machine.ID)] = api.MachineStatusOut{
					Connected:   connected,
					RttMs:       rttMilliseconds,
					OutpostHash: machine.OutpostHash,
				}
			}
			return nil
		}
	})
}
