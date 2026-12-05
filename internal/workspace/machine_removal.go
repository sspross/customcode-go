package workspace

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/wire"
)

const uninstallParameter = "uninstall"

type MachineRemoval struct {
	MachineID   int
	MachineName string
	Connection  *outposthub.Connection
	Transaction *sql.Tx
}

type MachineRemovalHook func(ctx context.Context, removal MachineRemoval)

var (
	removalHooksLock  sync.Mutex
	removalHooksByHub = map[*outposthub.Hub][]MachineRemovalHook{}
)

func BeforeMachineRemoval(hub *outposthub.Hub, hook MachineRemovalHook) {
	removalHooksLock.Lock()
	defer removalHooksLock.Unlock()
	removalHooksByHub[hub] = append(removalHooksByHub[hub], hook)
}

func removalHooksOf(hub *outposthub.Hub) []MachineRemovalHook {
	removalHooksLock.Lock()
	defer removalHooksLock.Unlock()
	return append([]MachineRemovalHook(nil), removalHooksByHub[hub]...)
}

func uninstallWanted(writer http.ResponseWriter, request *http.Request) (wanted, isValid bool) {
	raw := request.URL.Query().Get(uninstallParameter)
	if raw == "" {
		return false, true
	}
	wanted, err := strconv.ParseBool(raw)
	if err != nil {
		restrequest.WriteFindings(writer, restrequest.Finding{
			Type:     "bool_parsing",
			Location: []any{restrequest.QueryLocation, uninstallParameter},
			Message:  "Input should be a valid boolean, unable to interpret input",
		})
		return false, false
	}
	return wanted, true
}

func (h handlers) deleteMachine(writer http.ResponseWriter, request *http.Request) {
	machineID, isValid := restrequest.PathID(writer, request, "machine_id")
	if !isValid {
		return
	}
	uninstall, isValid := uninstallWanted(writer, request)
	if !isValid {
		return
	}
	removed := api.MachineRemovalOut{UninstallCommand: outpostpath.UninstallCommand}
	var answered <-chan struct{}
	stopExpectingTheAnswer := func() {}
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		machine, err := machineByID(request.Context(), transaction, machineID)
		if err != nil {
			return err
		}
		if machine.ProjectsCount > 0 {
			return restrequest.Refusal{Status: http.StatusConflict, Detail: fmt.Sprintf(
				"Machine '%s' still has %d Project(s) pointing at it — move or delete them first.", machine.Name, machine.ProjectsCount)}
		}
		removal := h.removalOf(transaction, machine)
		for _, hook := range removalHooksOf(h.hub) {
			hook(request.Context(), removal)
		}
		if _, err := transaction.ExecContext(request.Context(), "DELETE FROM machine WHERE id = ?", machineID); err != nil {
			return fmt.Errorf("delete machine: %w", err)
		}
		if uninstall && removal.Connection != nil {
			answered, stopExpectingTheAnswer = uninstallAnswersOf(h.hub).expectFrom(removal.Connection)
			removed.UninstallSent = removal.Connection.Send(wire.Uninstall{}) == nil
		}
		return nil
	})
	defer stopExpectingTheAnswer()
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	removed.UninstallAcknowledged = removed.UninstallSent && answeredInTime(request.Context(), answered)
	httpserver.WriteJSON(writer, http.StatusOK, removed)
}

func (h handlers) removalOf(transaction *sql.Tx, machine api.MachineOut) MachineRemoval {
	removal := MachineRemoval{MachineID: machine.ID, MachineName: machine.Name, Transaction: transaction}
	if connection, connected := h.hub.Connection(machine.ID); connected {
		removal.Connection = connection
	}
	return removal
}
