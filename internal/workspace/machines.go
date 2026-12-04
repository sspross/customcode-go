package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const machineColumns = `SELECT machine.id, machine.name, machine.hostname, machine.color, machine.enrolled_at,
	machine.last_seen_at, machine.outpost_version, machine.outpost_os, machine.outpost_arch, machine.outpost_hash,
	(SELECT count(*) FROM project WHERE project.machine_id = machine.id)
	FROM machine`

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type rowScanner interface {
	Scan(destinations ...any) error
}

func scanMachine(row rowScanner) (api.MachineOut, error) {
	var machine api.MachineOut
	var enrolledAt, lastSeenAt sql.NullString
	err := row.Scan(&machine.ID, &machine.Name, &machine.Hostname, &machine.Color, &enrolledAt, &lastSeenAt,
		&machine.Outpost.Version, &machine.Outpost.Os, &machine.Outpost.Arch, &machine.Outpost.Hash, &machine.ProjectsCount)
	if err != nil {
		return api.MachineOut{}, err
	}
	completeOutpost(&machine.Outpost, lastSeenAt.Valid)
	machine.Enrolled = enrolledAt.Valid
	if lastSeenAt.Valid {
		moment, err := store.ParseTimestamp(lastSeenAt.String)
		if err != nil {
			return api.MachineOut{}, err
		}
		machine.LastSeenAt = &moment
	}
	return machine, nil
}

func machineByID(ctx context.Context, source queryer, machineID int) (api.MachineOut, error) {
	machine, err := scanMachine(source.QueryRowContext(ctx, machineColumns+" WHERE machine.id = ?", machineID))
	if errors.Is(err, sql.ErrNoRows) {
		return api.MachineOut{}, errNotFound
	}
	if err != nil {
		return api.MachineOut{}, fmt.Errorf("read machine: %w", err)
	}
	return machine, nil
}

func (h handlers) listMachines(writer http.ResponseWriter, request *http.Request) {
	machines, err := h.machines(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	outdated, err := machinesHoldingAnOutdatedEndpointList(request.Context(), h.store.DB(), h.outpostEndpoints)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	for index := range machines {
		h.overlayLiveState(&machines[index], outdated[machines[index].ID])
	}
	httpserver.WriteJSON(writer, http.StatusOK, machines)
}

func (h handlers) machines(ctx context.Context) ([]api.MachineOut, error) {
	rows, err := h.store.DB().QueryContext(ctx, machineColumns+" ORDER BY machine.name, machine.id")
	if err != nil {
		return nil, fmt.Errorf("list machines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	machines := []api.MachineOut{}
	for rows.Next() {
		machine, err := scanMachine(rows)
		if err != nil {
			return nil, fmt.Errorf("read machine: %w", err)
		}
		machines = append(machines, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list machines: %w", err)
	}
	return machines, nil
}

func (h handlers) createMachine(writer http.ResponseWriter, request *http.Request) {
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	name := body.requiredText("name", maxNameCharacters)
	if body.refused(writer) {
		return
	}
	var enrollment api.MachineEnrollmentOut
	err := h.inTransaction(request.Context(), func(transaction *sql.Tx) error {
		_, taken, err := machineIDByName(request.Context(), transaction, name)
		if err != nil {
			return err
		}
		if taken {
			return refusal{status: http.StatusConflict, detail: fmt.Sprintf("A Machine named '%s' already exists.", name)}
		}
		machineID, err := insertMachine(request.Context(), transaction, name)
		if err != nil {
			return err
		}
		enrollment, err = mintEnrollment(request.Context(), transaction, h.url, machineID, name)
		return err
	})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, enrollment)
}

func (h handlers) editMachine(writer http.ResponseWriter, request *http.Request) {
	machineID, isValid := pathID(writer, request, "machine_id")
	if !isValid {
		return
	}
	body, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	color, _ := body.color()
	if body.refused(writer) {
		return
	}
	var machine api.MachineOut
	var outdated map[int]bool
	err := h.inTransaction(request.Context(), func(transaction *sql.Tx) error {
		if _, err := transaction.ExecContext(request.Context(), "UPDATE machine SET color = ? WHERE id = ?", color, machineID); err != nil {
			return fmt.Errorf("update machine: %w", err)
		}
		var err error
		if machine, err = machineByID(request.Context(), transaction, machineID); err != nil {
			return err
		}
		outdated, err = machinesHoldingAnOutdatedEndpointList(request.Context(), transaction, h.outpostEndpoints)
		return err
	})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	h.overlayLiveState(&machine, outdated[machine.ID])
	httpserver.WriteJSON(writer, http.StatusOK, machine)
}

func (h handlers) deleteMachine(writer http.ResponseWriter, request *http.Request) {
	machineID, isValid := pathID(writer, request, "machine_id")
	if !isValid {
		return
	}
	err := h.inTransaction(request.Context(), func(transaction *sql.Tx) error {
		machine, err := machineByID(request.Context(), transaction, machineID)
		if err != nil {
			return err
		}
		if machine.ProjectsCount > 0 {
			return refusal{status: http.StatusConflict, detail: fmt.Sprintf(
				"Machine '%s' still has %d Project(s) pointing at it — move or delete them first.", machine.Name, machine.ProjectsCount)}
		}
		if _, err := transaction.ExecContext(request.Context(), "DELETE FROM machine WHERE id = ?", machineID); err != nil {
			return fmt.Errorf("delete machine: %w", err)
		}
		return nil
	})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
