package editortunnel

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	EnablePattern  = "POST /api/machines/{machine_id}/editor-tunnel/enable"
	RestartPattern = "POST /api/machines/{machine_id}/editor-tunnel/restart"
	DisablePattern = "POST /api/machines/{machine_id}/editor-tunnel/disable"

	machineIDParameter = "machine_id"
	disconnectedDetail = "Machine '%s' is not connected: its Outpost must be dialed in before its editor tunnel can be changed."
	notEnabledDetail   = "Machine '%s' has no editor tunnel enabled, so there is nothing to restart."
)

type change struct {
	refusedFor func(machine machineRow) error
	apply      func(ctx context.Context, transaction *sql.Tx, machine machineRow) (wire.EditorTunnel, error)
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		live := liveOf(dependencies.Hub)
		outposthub.Handle(dependencies.Hub, func(ctx context.Context, connection *outposthub.Connection, status wire.EditorTunnelStatus) error {
			return live.take(ctx, dependencies.Store, connection, status)
		})
		workspace.BeforeMachineRemoval(dependencies.Hub, live.tearDownBeforeRemoval)
		for pattern, asked := range map[string]change{
			EnablePattern:  {apply: enable},
			RestartPattern: {refusedFor: restartWithoutATunnel, apply: restart},
			DisablePattern: {apply: disable},
		} {
			routes.Handle(pattern, account.RequireSession(dependencies.Store, live.changing(dependencies.Store, asked)))
		}
	})
}

func (live *liveTunnels) changing(opened *store.Store, asked change) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		machineID, isValid := restrequest.PathID(writer, request, machineIDParameter)
		if !isValid {
			return
		}
		if err := live.change(request.Context(), opened, machineID, asked); err != nil {
			restrequest.WriteFailure(writer, request, err)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	}
}

func (live *liveTunnels) change(ctx context.Context, opened *store.Store, machineID int, asked change) error {
	var (
		disconnected restrequest.Refusal
		connection   *outposthub.Connection
		message      wire.EditorTunnel
	)
	err := opened.InTransaction(ctx, func(transaction *sql.Tx) error {
		machine, exists, err := machineRowOf(ctx, transaction, machineID)
		if err != nil {
			return err
		}
		if !exists {
			return restrequest.ErrNotFound
		}
		if asked.refusedFor != nil {
			if err := asked.refusedFor(machine); err != nil {
				return err
			}
		}
		disconnected = restrequest.Refusal{Status: http.StatusConflict, Detail: fmt.Sprintf(disconnectedDetail, machine.name)}
		var connected bool
		if connection, connected = live.hub.Connection(machineID); !connected {
			return disconnected
		}
		message, err = asked.apply(ctx, transaction, machine)
		return err
	})
	if err != nil {
		return err
	}
	live.theUserDecidedOver(connection)
	if message.Action == wire.EditorTunnelEnable {
		live.forgetReportOf(machineID)
	}
	if err := connection.Send(message); err != nil {
		return disconnected
	}
	return nil
}

func enable(ctx context.Context, transaction *sql.Tx, machine machineRow) (wire.EditorTunnel, error) {
	otherNames, heldNames, err := otherMachines(ctx, transaction, machine.id)
	if err != nil {
		return wire.EditorTunnel{}, err
	}
	name := Name(machine.name, machine.id, otherNames, heldNames)
	if err := setDesiredState(ctx, transaction, machine.id, true, name); err != nil {
		return wire.EditorTunnel{}, err
	}
	return wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: name}, nil
}

func restartWithoutATunnel(machine machineRow) error {
	if machine.tunnelEnabled {
		return nil
	}
	return restrequest.Refusal{Status: http.StatusConflict, Detail: fmt.Sprintf(notEnabledDetail, machine.name)}
}

func restart(_ context.Context, _ *sql.Tx, machine machineRow) (wire.EditorTunnel, error) {
	return wire.EditorTunnel{Action: wire.EditorTunnelRestart, Name: machine.tunnelName}, nil
}

func disable(ctx context.Context, transaction *sql.Tx, machine machineRow) (wire.EditorTunnel, error) {
	if err := setDesiredState(ctx, transaction, machine.id, false, ""); err != nil {
		return wire.EditorTunnel{}, err
	}
	return wire.EditorTunnel{Action: wire.EditorTunnelDisable}, nil
}

func (live *liveTunnels) take(ctx context.Context, opened *store.Store, connection *outposthub.Connection, status wire.EditorTunnelStatus) error {
	if !wire.IsEditorTunnelState(status.State) {
		return fmt.Errorf("editor_tunnel_status of machine %d names the unknown state %q; dropped", connection.MachineID(), status.State)
	}
	if !live.keep(connection, status, time.Now().UTC()) {
		return nil
	}
	machine, exists, err := machineRowOf(ctx, opened.DB(), connection.MachineID())
	if err != nil || !exists {
		return err
	}
	switch {
	case machine.tunnelEnabled && status.State == wire.EditorTunnelOff:
		slog.InfoContext(ctx, "the Machine reports no editor tunnel but its row says enabled; sending enable again",
			"machine", machine.id, "name", machine.tunnelName)
		live.forgetReportOf(machine.id)
		return connection.Send(wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: machine.tunnelName})
	case !machine.tunnelEnabled && status.State != wire.EditorTunnelOff:
		slog.InfoContext(ctx, "the Machine reports an editor tunnel but its row says disabled; sending disable again",
			"machine", machine.id, "state", status.State)
		return connection.Send(wire.EditorTunnel{Action: wire.EditorTunnelDisable})
	}
	return nil
}

func (live *liveTunnels) tearDownBeforeRemoval(ctx context.Context, removal workspace.MachineRemoval) {
	machine, exists, err := machineRowOf(ctx, removal.Transaction, removal.MachineID)
	if err != nil {
		slog.ErrorContext(ctx, "read the editor tunnel of the Machine being removed", "machine", removal.MachineID, "error", err)
	}
	ownsTunnelState := (exists && machine.tunnelEnabled) || live.reportsATunnel(removal.MachineID)
	if removal.Connection != nil && ownsTunnelState {
		_ = removal.Connection.Send(wire.EditorTunnel{Action: wire.EditorTunnelDisable})
	}
	if removal.Connection != nil {
		live.theUserDecidedOver(removal.Connection)
	}
	live.forgetReportOf(removal.MachineID)
}
