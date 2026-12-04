package editortunnel

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		live := liveOf(dependencies.Hub)
		return func(ctx context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			machines, err := machineRows(ctx, dependencies.Store.DB())
			if err != nil {
				return fmt.Errorf("tunnels of the status poll: %w", err)
			}
			for _, machine := range machines {
				status.Tunnels[strconv.Itoa(machine.id)] = api.EditorTunnelOut{
					Enabled: machine.tunnelEnabled,
					Name:    machine.tunnelName,
					Report:  live.reportOf(machine.id),
				}
			}
			return nil
		}
	})
}
