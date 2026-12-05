package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const projectColumns = `SELECT project.id, project.name, project.machine_id, machine.name, project.remote_dir,
	project.color, project.pinned
	FROM project LEFT JOIN machine ON machine.id = project.machine_id`

func scanProject(row rowScanner) (api.ProjectOut, error) {
	var project api.ProjectOut
	var machineID sql.NullInt64
	var machineName sql.NullString
	err := row.Scan(&project.ID, &project.Name, &machineID, &machineName, &project.RemoteDir, &project.Color, &project.Pinned)
	if err != nil {
		return api.ProjectOut{}, err
	}
	if machineID.Valid {
		id := int(machineID.Int64)
		project.MachineID = &id
		project.MachineName = &machineName.String
	}
	return project, nil
}

func projectByID(ctx context.Context, source queryer, projectID int) (api.ProjectOut, error) {
	project, err := scanProject(source.QueryRowContext(ctx, projectColumns+" WHERE project.id = ?", projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return api.ProjectOut{}, restrequest.ErrNotFound
	}
	if err != nil {
		return api.ProjectOut{}, fmt.Errorf("read project: %w", err)
	}
	return project, nil
}

func requireMachine(ctx context.Context, source queryer, machineID int) error {
	var exists bool
	if err := source.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM machine WHERE id = ?)", machineID).Scan(&exists); err != nil {
		return fmt.Errorf("look up machine: %w", err)
	}
	if !exists {
		return restrequest.ErrNotFound
	}
	return nil
}

func (h handlers) listProjects(writer http.ResponseWriter, request *http.Request) {
	projects, err := h.projects(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, projects)
}

func (h handlers) projects(ctx context.Context) ([]api.ProjectOut, error) {
	rows, err := h.store.DB().QueryContext(ctx, projectColumns+" ORDER BY project.pinned DESC, project.name, project.id")
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	projects := []api.ProjectOut{}
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("read project: %w", err)
		}
		projects = append(projects, project)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

func (h handlers) createProject(writer http.ResponseWriter, request *http.Request) {
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	name := body.requiredText("name", maxNameCharacters)
	machineID, _ := body.machineID()
	remoteDir := body.requiredText("remote_dir", maxRemoteDirCharacter)
	if body.Refused(writer) {
		return
	}
	var project api.ProjectOut
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		if machineID != nil {
			if err := requireMachine(request.Context(), transaction, *machineID); err != nil {
				return err
			}
		}
		inserted, err := transaction.ExecContext(request.Context(),
			"INSERT INTO project (name, machine_id, remote_dir, created_at) VALUES (?, ?, ?, ?)",
			name, machineID, remoteDir, store.Timestamp(time.Now()))
		if err != nil {
			return fmt.Errorf("insert project: %w", err)
		}
		projectID, err := inserted.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert project: %w", err)
		}
		project, err = projectByID(request.Context(), transaction, int(projectID))
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, project)
}

func (h handlers) editProject(writer http.ResponseWriter, request *http.Request) {
	projectID, isValid := restrequest.PathID(writer, request, "project_id")
	if !isValid {
		return
	}
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	machineID, machineSent := body.machineID()
	color, colorSent := body.color()
	pinned, pinnedSent := body.pinned()
	if body.Refused(writer) {
		return
	}
	var project api.ProjectOut
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		if _, err := projectByID(ctx, transaction, projectID); err != nil {
			return err
		}
		if machineSent {
			if machineID != nil {
				if err := requireMachine(ctx, transaction, *machineID); err != nil {
					return err
				}
			}
			if _, err := transaction.ExecContext(ctx, "UPDATE project SET machine_id = ? WHERE id = ?", machineID, projectID); err != nil {
				return fmt.Errorf("update project machine: %w", err)
			}
		}
		if colorSent {
			if _, err := transaction.ExecContext(ctx, "UPDATE project SET color = ? WHERE id = ?", color, projectID); err != nil {
				return fmt.Errorf("update project color: %w", err)
			}
		}
		if pinnedSent {
			if _, err := transaction.ExecContext(ctx, "UPDATE project SET pinned = ? WHERE id = ?", pinned, projectID); err != nil {
				return fmt.Errorf("update project pin: %w", err)
			}
		}
		var err error
		project, err = projectByID(ctx, transaction, projectID)
		return err
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, project)
}

func (h handlers) deleteProject(writer http.ResponseWriter, request *http.Request) {
	projectID, isValid := restrequest.PathID(writer, request, "project_id")
	if !isValid {
		return
	}
	var deletedTerminalIDs []int
	err := h.store.InTransaction(request.Context(), func(transaction *sql.Tx) error {
		ctx := request.Context()
		var err error
		deletedTerminalIDs, err = terminalIDsOfProject(ctx, transaction, projectID)
		if err != nil {
			return err
		}
		deleted, err := transaction.ExecContext(ctx, "DELETE FROM project WHERE id = ?", projectID)
		if err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		count, err := deleted.RowsAffected()
		if err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		if count == 0 {
			return restrequest.ErrNotFound
		}
		return nil
	})
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	for _, terminalID := range deletedTerminalIDs {
		h.terminals.Close(terminalID)
		h.tokens.Unregister(terminalID)
	}
	writer.WriteHeader(http.StatusNoContent)
}

func terminalIDsOfProject(ctx context.Context, transaction *sql.Tx, projectID int) ([]int, error) {
	rows, err := transaction.QueryContext(ctx,
		"SELECT terminal.id FROM terminal JOIN session ON session.id = terminal.session_id WHERE session.project_id = ? ORDER BY terminal.id",
		projectID)
	if err != nil {
		return nil, fmt.Errorf("list terminals of project: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read terminal of project: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list terminals of project: %w", err)
	}
	return ids, nil
}

func (h handlers) deleteRow(writer http.ResponseWriter, request *http.Request, statement string, id int) (deleted bool) {
	result, err := h.store.DB().ExecContext(request.Context(), statement, id)
	if err != nil {
		httpserver.WriteInternalError(writer, request, fmt.Errorf("delete row: %w", err))
		return false
	}
	count, err := result.RowsAffected()
	if err != nil {
		httpserver.WriteInternalError(writer, request, fmt.Errorf("delete row: %w", err))
		return false
	}
	if count == 0 {
		restrequest.WriteFailure(writer, request, restrequest.ErrNotFound)
		return false
	}
	writer.WriteHeader(http.StatusNoContent)
	return true
}
