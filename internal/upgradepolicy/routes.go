package upgradepolicy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	upgradePattern       = "/api/machines/{machine_id}/upgrade"
	machineIDSegment     = "machine_id"
	notFoundDetail       = "Not Found"
	notConnectedDetail   = "Machine '%s' is not connected."
	noBuildServedDetail  = "This server has no Outpost build for the platform of '%s'."
	machineNameStatement = "SELECT name FROM machine WHERE id = ?"
)

type face struct {
	store    *store.Store
	upgrades *upgrades
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		policy := &upgrades{hub: dependencies.Hub, terminals: dependencies.Terminals, offeredTo: map[int]*outposthub.Connection{}, failed: map[int]string{}, shown: shownFailuresOf(dependencies.Hub)}
		served := face{store: dependencies.Store, upgrades: policy}
		routes.Handle("GET "+upgradePattern, account.RequireSession(dependencies.Store, http.HandlerFunc(served.preview)))
		routes.Handle("POST "+upgradePattern, account.RequireSession(dependencies.Store, http.HandlerFunc(served.upgradeNow)))
		dependencies.Hub.OnConnect(func(_ context.Context, connection *outposthub.Connection, _ wire.Hello) {
			policy.stopShowingTheFailureOfACurrentOutpost(connection)
			policy.upgradeWhenIdle(connection)
		})
		dependencies.Hub.OnDisconnect(policy.forget)
		outposthub.Handle(dependencies.Hub, policy.rememberFailure)
		policy.watchTerminals()
	})
}

func (f face) machineName(writer http.ResponseWriter, request *http.Request) (machineID int, name string, found bool) {
	machineID, err := strconv.Atoi(request.PathValue(machineIDSegment))
	if err == nil {
		err = f.store.DB().QueryRowContext(request.Context(), machineNameStatement, machineID).Scan(&name)
	}
	var notANumber *strconv.NumError
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.As(err, &notANumber):
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return 0, "", false
	case err != nil:
		httpserver.WriteInternalError(writer, request, fmt.Errorf("read machine %d: %w", machineID, err))
		return 0, "", false
	}
	return machineID, name, true
}

func (f face) preview(writer http.ResponseWriter, request *http.Request) {
	machineID, _, found := f.machineName(writer, request)
	if !found {
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, api.OutpostUpgradeOut{RunningTerminals: f.upgrades.runningTerminals(machineID)})
}

func (f face) upgradeNow(writer http.ResponseWriter, request *http.Request) {
	machineID, name, found := f.machineName(writer, request)
	if !found {
		return
	}
	connection, connected := f.upgrades.hub.Connection(machineID)
	if !connected {
		httpserver.WriteDetail(writer, http.StatusConflict, fmt.Sprintf(notConnectedDetail, name))
		return
	}
	target, served := targetFor(connection.Outpost())
	if !served {
		httpserver.WriteDetail(writer, http.StatusConflict, fmt.Sprintf(noBuildServedDetail, name))
		return
	}
	target.Retry = true
	if err := connection.Send(target); err != nil {
		httpserver.WriteDetail(writer, http.StatusConflict, fmt.Sprintf(notConnectedDetail, name))
		return
	}
	f.upgrades.shown.forget(machineID)
	writer.WriteHeader(http.StatusAccepted)
}
