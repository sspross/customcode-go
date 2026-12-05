package workspace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/layout"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	NoMachineDetail       = "This Project has no Machine — link a Machine first, then open it."
	foreignTerminalDetail = "layout references a Terminal not in this Session"
	noLayout              = "{}"
	layoutField           = "layout"
)

var errNoMachine = restrequest.Refusal{Status: http.StatusConflict, Detail: NoMachineDetail}

func terminalIDs(ctx context.Context, transaction *sql.Tx, sessionID int) ([]int, error) {
	rows, err := transaction.QueryContext(ctx, "SELECT id FROM terminal WHERE session_id = ? ORDER BY created_at, id", sessionID)
	if err != nil {
		return nil, fmt.Errorf("list terminals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read terminal: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list terminals: %w", err)
	}
	return ids, nil
}

func reconciledSession(sessionID, projectID int, storedLayout string, ids []int) (out api.OpenProjectOut, reconciledLayout string, err error) {
	out = api.OpenProjectOut{SessionID: sessionID, ProjectID: projectID, Terminals: []api.TerminalOut{}, Layout: json.RawMessage("null")}
	for _, id := range ids {
		out.Terminals = append(out.Terminals, api.TerminalOut{ID: id})
	}
	node := layout.Reconcile([]byte(storedLayout), ids)
	if node == nil {
		return out, noLayout, nil
	}
	encoded, err := json.Marshal(node)
	if err != nil {
		return api.OpenProjectOut{}, "", fmt.Errorf("encode layout: %w", err)
	}
	out.Layout = encoded
	return out, string(encoded), nil
}

func (h handlers) openProject(writer http.ResponseWriter, request *http.Request) {
	projectID, isValid := restrequest.PathID(writer, request, "project_id")
	if !isValid {
		return
	}
	var out api.OpenProjectOut
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		project, err := projectByID(ctx, transaction, projectID)
		if err != nil {
			return err
		}
		if project.MachineID == nil {
			return errNoMachine
		}
		if _, err := transaction.ExecContext(ctx,
			"INSERT INTO session (project_id, layout, created_at) VALUES (?, ?, ?) ON CONFLICT (project_id) DO NOTHING",
			projectID, noLayout, store.Timestamp(time.Now())); err != nil {
			return fmt.Errorf("insert session: %w", err)
		}
		var sessionID int
		var storedLayout string
		if err := transaction.QueryRowContext(ctx, "SELECT id, layout FROM session WHERE project_id = ?", projectID).
			Scan(&sessionID, &storedLayout); err != nil {
			return fmt.Errorf("read session: %w", err)
		}
		ids, err := terminalIDs(ctx, transaction, sessionID)
		if err != nil {
			return err
		}
		var reconciledLayout string
		out, reconciledLayout, err = reconciledSession(sessionID, projectID, storedLayout, ids)
		if err != nil {
			return err
		}
		if reconciledLayout == storedLayout {
			return nil
		}
		return storeLayout(ctx, transaction, sessionID, reconciledLayout)
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, out)
}

func storeLayout(ctx context.Context, transaction *sql.Tx, sessionID int, encodedLayout string) error {
	if _, err := transaction.ExecContext(ctx, "UPDATE session SET layout = ? WHERE id = ?", encodedLayout, sessionID); err != nil {
		return fmt.Errorf("update session layout: %w", err)
	}
	return nil
}

func (h handlers) createTerminal(writer http.ResponseWriter, request *http.Request) {
	sessionID, isValid := restrequest.PathID(writer, request, "session_id")
	if !isValid {
		return
	}
	var terminalID int64
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		var machineID sql.NullInt64
		err := transaction.QueryRowContext(ctx,
			"SELECT project.machine_id FROM session JOIN project ON project.id = session.project_id WHERE session.id = ?", sessionID).
			Scan(&machineID)
		if errors.Is(err, sql.ErrNoRows) {
			return restrequest.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read session: %w", err)
		}
		if !machineID.Valid {
			return errNoMachine
		}
		if connection, connected := h.hub.Connection(int(machineID.Int64)); connected {
			if fitness := ConfigStates(h.hub, connection).Fitness(); !fitness.Fit() {
				return restrequest.Refusal{Status: http.StatusConflict, Detail: fitness.Refusal()}
			}
		}
		inserted, err := transaction.ExecContext(ctx, "INSERT INTO terminal (session_id, created_at) VALUES (?, ?)",
			sessionID, store.Timestamp(time.Now()))
		if err != nil {
			return fmt.Errorf("insert terminal: %w", err)
		}
		terminalID, err = inserted.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert terminal: %w", err)
		}
		return nil
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, api.TerminalOut{ID: int(terminalID)})
}

func (h handlers) deleteTerminal(writer http.ResponseWriter, request *http.Request) {
	terminalID, isValid := restrequest.PathID(writer, request, "terminal_id")
	if !isValid {
		return
	}
	if h.deleteRow(writer, request, "DELETE FROM terminal WHERE id = ?", terminalID) {
		h.terminals.Close(terminalID)
		h.tokens.Unregister(terminalID)
	}
}

func (h handlers) saveLayout(writer http.ResponseWriter, request *http.Request) {
	sessionID, isValid := restrequest.PathID(writer, request, "session_id")
	if !isValid {
		return
	}
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	var node *layout.Node
	if raw, sent := body.Required(layoutField); sent {
		parsed, err := layout.Parse(raw)
		if err != nil {
			body.Found("value_error", "Value error, "+err.Error(), layoutField)
		}
		node = parsed
	}
	if body.Refused(writer) {
		return
	}
	var out api.OpenProjectOut
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		var projectID int
		err := transaction.QueryRowContext(ctx, "SELECT project_id FROM session WHERE id = ?", sessionID).Scan(&projectID)
		if errors.Is(err, sql.ErrNoRows) {
			return restrequest.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read session: %w", err)
		}
		ids, err := terminalIDs(ctx, transaction, sessionID)
		if err != nil {
			return err
		}
		for _, paneID := range node.PaneIDs() {
			if !slices.Contains(ids, paneID) {
				return restrequest.Refusal{Status: http.StatusUnprocessableEntity, Detail: foreignTerminalDetail}
			}
		}
		encoded, err := json.Marshal(node)
		if err != nil {
			return fmt.Errorf("encode layout: %w", err)
		}
		if err := storeLayout(ctx, transaction, sessionID, string(encoded)); err != nil {
			return err
		}
		out, _, err = reconciledSession(sessionID, projectID, string(encoded), ids)
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, out)
}
