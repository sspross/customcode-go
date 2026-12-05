package terminalsocket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/envvars"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/spawnenv"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	maxViewerFrameBytes = 1 << 20
	notFoundDetail      = "Not Found"
	resizeType          = "resize"
	respawnType         = "respawn"
	noTokenRefusal      = "The server could not issue this Terminal's token. Its log names the reason."
	noVariablesRefusal  = "The server could not read this Project's environment variables. Its log names the reason."
)

type sockets struct {
	store     *store.Store
	hub       *outposthub.Hub
	terminals *terminal.Registry
	bound     *bindings
	tokens    *terminaltoken.Index
}

type spawnTarget struct {
	projectID int
	machineID sql.NullInt64
	remoteDir string
}

type viewerControl struct {
	Type string   `json:"type"`
	Cols *float64 `json:"cols"`
	Rows *float64 `json:"rows"`
}

type requestShell func(pty terminal.RemotePTY, dir string, env map[string]string) (requested bool)

func (s sockets) spawnTargetOf(ctx context.Context, terminalID uint32) (target spawnTarget, found bool, err error) {
	err = s.store.DB().QueryRowContext(ctx,
		`SELECT project.id, project.machine_id, project.remote_dir FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 JOIN project ON project.id = session.project_id
		 WHERE terminal.id = ?`, terminalID).Scan(&target.projectID, &target.machineID, &target.remoteDir)
	if errors.Is(err, sql.ErrNoRows) {
		return spawnTarget{}, false, nil
	}
	if err != nil {
		return spawnTarget{}, false, fmt.Errorf("read the project of terminal %d: %w", terminalID, err)
	}
	return target, true, nil
}

func (s sockets) connectionOf(target spawnTarget) (connection *outposthub.Connection, connected bool) {
	if !target.machineID.Valid {
		return nil, false
	}
	return s.hub.Connection(int(target.machineID.Int64))
}

func (s sockets) request(ctx context.Context, runtime *terminal.Runtime, shell requestShell, terminalID uint32, target spawnTarget) {
	s.bound.machineTurn.Lock()
	defer s.bound.machineTurn.Unlock()
	if connection, connected := s.connectionOf(target); connected {
		s.reattachOnceInMachineTurn(ctx, connection)
	}
	s.requestInMachineTurn(ctx, runtime, shell, terminalID, target)
}

func (s sockets) requestInMachineTurn(
	ctx context.Context, runtime *terminal.Runtime, shell requestShell, terminalID uint32, target spawnTarget,
) {
	connection, connected := s.connectionOf(target)
	if !connected {
		return
	}
	reported := workspace.ConfigStates(s.hub, connection)
	if fitness := reported.Fitness(); !fitness.Fit() {
		runtime.RefuseSpawn(fitness.Refusal())
		return
	}
	token, err := terminaltoken.Of(ctx, s.store, int(terminalID))
	if err != nil {
		slog.ErrorContext(ctx, "terminal could not be given its token", "terminal_id", terminalID, "error", err)
		runtime.RefuseSpawn(noTokenRefusal)
		return
	}
	projectVariables, err := envvars.In(s.store).SpawnOverlay(ctx, target.projectID)
	if err != nil {
		slog.ErrorContext(ctx, "terminal could not be given its project's variables", "terminal_id", terminalID, "error", err)
		runtime.RefuseSpawn(noVariablesRefusal)
		return
	}
	pty := remotePTY{
		connection: connection, terminalID: terminalID, bound: s.bound,
		beforeTheOutpostHearsOfTheSpawn: func() { s.tokens.Register(int(terminalID), token) },
	}
	shell(pty, target.remoteDir, spawnenv.Compose(projectVariables, reported.Applied(), token))
}

func (s sockets) serveViewer(writer http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	parsedID, err := strconv.ParseUint(request.PathValue(terminalIDSegment), 10, 32)
	if err != nil {
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return
	}
	terminalID := uint32(parsedID)
	_, found, err := s.spawnTargetOf(ctx, terminalID)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	if !found {
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return
	}
	socket, err := websocket.Accept(writer, request, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		return
	}
	defer func() { _ = socket.CloseNow() }()
	socket.SetReadLimit(maxViewerFrameBytes)

	runtime := s.terminals.GetOrCreate(int(terminalID))
	viewer := runtime.Attach(func(frame terminal.Frame) error {
		if frame.IsControl {
			return socket.Write(ctx, websocket.MessageText, frame.Data)
		}
		return socket.Write(ctx, websocket.MessageBinary, frame.Data)
	})
	defer runtime.Detach(viewer)
	target, found, err := s.spawnTargetOf(ctx, terminalID)
	_, connected := s.connectionOf(target)
	switch {
	case err != nil:
		slog.ErrorContext(ctx, "terminal viewer could not read its project", "terminal_id", terminalID, "error", err)
		return
	case !found:
		s.terminals.Close(int(terminalID))
		s.tokens.Unregister(int(terminalID))
	case connected:
		s.request(ctx, runtime, runtime.Start, terminalID, target)
	default:
		if target.machineID.Valid {
			s.bound.bindUnlessBound(terminalID, int(target.machineID.Int64))
		}
		runtime.MarkUnreachable()
	}

	for {
		messageType, data, err := socket.Read(ctx)
		if err != nil {
			return
		}
		if messageType == websocket.MessageBinary {
			runtime.Write(data)
			continue
		}
		s.obey(ctx, runtime, terminalID, data)
	}
}

func (s sockets) obey(ctx context.Context, runtime *terminal.Runtime, terminalID uint32, data []byte) {
	var control viewerControl
	if err := json.Unmarshal(data, &control); err != nil {
		return
	}
	switch control.Type {
	case resizeType:
		if control.Cols != nil && control.Rows != nil {
			runtime.Resize(clampedWindowSize(*control.Cols), clampedWindowSize(*control.Rows))
		}
	case respawnType:
		target, found, err := s.spawnTargetOf(ctx, terminalID)
		if err != nil || !found {
			return
		}
		s.request(ctx, runtime, runtime.Respawn, terminalID, target)
	}
}

func clampedWindowSize(reported float64) int {
	return int(min(max(reported, wire.MinWindowCells), wire.MaxWindowCells))
}
