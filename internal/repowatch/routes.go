package repowatch

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	RefreshPattern = "POST /api/projects/{project_id}/repo-status/refresh"

	projectIDParameter = "project_id"
	requestIDBytes     = 16
	notFoundDetail     = "Not Found"
	disconnectedDetail = "This Project's Machine is not connected. Its Outpost must be connected before the repo status can be refreshed."
)

type watcher struct {
	hub      *outposthub.Hub
	readings *Store
	now      func() time.Time
}

type watchedProject struct {
	id        int
	machineID int
	remoteDir string
}

type validationFinding struct {
	Type     string   `json:"type"`
	Location []string `json:"loc"`
	Message  string   `json:"msg"`
}

type validationBody struct {
	Detail []validationFinding `json:"detail"`
}

var (
	watchersLock  sync.Mutex
	watchersByHub = map[*outposthub.Hub]*watcher{}
)

func watcherOf(hub *outposthub.Hub) *watcher {
	watchersLock.Lock()
	defer watchersLock.Unlock()
	if watching, known := watchersByHub[hub]; known {
		return watching
	}
	watching := &watcher{hub: hub, readings: NewStore(), now: time.Now}
	watchersByHub[hub] = watching
	return watching
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		watching := watcherOf(dependencies.Hub)
		outposthub.Handle(dependencies.Hub, func(_ context.Context, connection *outposthub.Connection, result wire.RepoStatusResult) error {
			watching.readings.Record(connection.MachineID(), result, watching.now())
			return nil
		})
		dependencies.Hub.OnDisconnect(func(connection *outposthub.Connection) {
			watching.readings.DropPendingOf(connection.MachineID())
		})
		routes.Handle(RefreshPattern, account.RequireSession(dependencies.Store, watching.refresh(dependencies.Store)))
	})
}

func (watching *watcher) refresh(opened *store.Store) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		projectID, err := strconv.Atoi(request.PathValue(projectIDParameter))
		if err != nil {
			httpserver.WriteJSON(writer, http.StatusUnprocessableEntity, validationBody{Detail: []validationFinding{{
				Type:     "int_parsing",
				Location: []string{"path", projectIDParameter},
				Message:  "Input should be a valid integer, unable to parse string as an integer",
			}}})
			return
		}
		project, exists, err := projectWatched(request.Context(), opened, projectID)
		if err != nil {
			httpserver.WriteInternalError(writer, request, err)
			return
		}
		if !exists {
			httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
			return
		}
		connection, connected := watching.hub.Connection(project.machineID)
		if project.machineID == 0 || !connected {
			httpserver.WriteDetail(writer, http.StatusConflict, disconnectedDetail)
			return
		}
		requestID, err := newRequestID()
		if err != nil {
			httpserver.WriteInternalError(writer, request, err)
			return
		}
		watching.readings.ClaimRefresh(Asking{ProjectID: project.id, MachineID: project.machineID, RequestID: requestID}, watching.now())
		if err := connection.Send(wire.RepoStatus{RequestID: requestID, Dir: project.remoteDir, IncludeGitHub: true}); err != nil {
			watching.readings.DropPendingOf(project.machineID)
			httpserver.WriteDetail(writer, http.StatusConflict, disconnectedDetail)
			return
		}
		writer.WriteHeader(http.StatusAccepted)
	}
}

func (watching *watcher) askIfDue(ctx context.Context, opened *store.Store, projectID int) error {
	project, exists, err := projectWatched(ctx, opened, projectID)
	if err != nil || !exists || project.machineID == 0 {
		return err
	}
	connection, connected := watching.hub.Connection(project.machineID)
	if !connected {
		return nil
	}
	requestID, err := newRequestID()
	if err != nil {
		return err
	}
	claim := watching.readings.ClaimDue(Asking{
		ProjectID:       project.id,
		MachineID:       project.machineID,
		RequestID:       requestID,
		OutpostOutdated: !version.Same(connection.Outpost().Version, version.Version),
	}, watching.now())
	if !claim.Due {
		return nil
	}
	if err := connection.Send(wire.RepoStatus{RequestID: requestID, Dir: project.remoteDir, IncludeGitHub: claim.IncludeGitHub}); err != nil {
		watching.readings.DropPendingOf(project.machineID)
	}
	return nil
}

func projectWatched(ctx context.Context, opened *store.Store, projectID int) (project watchedProject, exists bool, err error) {
	var machineID sql.NullInt64
	project.id = projectID
	err = opened.DB().QueryRowContext(ctx, "SELECT machine_id, remote_dir FROM project WHERE id = ?", projectID).
		Scan(&machineID, &project.remoteDir)
	if errors.Is(err, sql.ErrNoRows) {
		return watchedProject{}, false, nil
	}
	if err != nil {
		return watchedProject{}, false, fmt.Errorf("read the project whose repo status is asked for: %w", err)
	}
	project.machineID = int(machineID.Int64)
	return project, true, nil
}

func newRequestID() (string, error) {
	raw := make([]byte, requestIDBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("draw a repo status request id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
