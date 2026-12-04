package editortunnel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type machineRow struct {
	id            int
	name          string
	tunnelEnabled bool
	tunnelName    string
}

func machineRowOf(ctx context.Context, source queryer, machineID int) (machine machineRow, exists bool, err error) {
	machine.id = machineID
	err = source.QueryRowContext(ctx, "SELECT name, tunnel_enabled, tunnel_name FROM machine WHERE id = ?", machineID).
		Scan(&machine.name, &machine.tunnelEnabled, &machine.tunnelName)
	if errors.Is(err, sql.ErrNoRows) {
		return machineRow{}, false, nil
	}
	if err != nil {
		return machineRow{}, false, fmt.Errorf("read the editor tunnel of machine %d: %w", machineID, err)
	}
	return machine, true, nil
}

func machineRows(ctx context.Context, source queryer) ([]machineRow, error) {
	rows, err := source.QueryContext(ctx, "SELECT id, name, tunnel_enabled, tunnel_name FROM machine ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("read the editor tunnels: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var machines []machineRow
	for rows.Next() {
		var machine machineRow
		if err := rows.Scan(&machine.id, &machine.name, &machine.tunnelEnabled, &machine.tunnelName); err != nil {
			return nil, fmt.Errorf("read an editor tunnel: %w", err)
		}
		machines = append(machines, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the editor tunnels: %w", err)
	}
	return machines, nil
}

func otherMachines(ctx context.Context, source queryer, machineID int) (names, heldTunnelNames []string, err error) {
	machines, err := machineRows(ctx, source)
	if err != nil {
		return nil, nil, err
	}
	for _, other := range machines {
		if other.id == machineID {
			continue
		}
		names = append(names, other.name)
		if other.tunnelName != "" {
			heldTunnelNames = append(heldTunnelNames, other.tunnelName)
		}
	}
	return names, heldTunnelNames, nil
}

func setDesiredState(ctx context.Context, transaction *sql.Tx, machineID int, enabled bool, name string) error {
	if _, err := transaction.ExecContext(ctx, "UPDATE machine SET tunnel_enabled = ?, tunnel_name = ? WHERE id = ?", enabled, name, machineID); err != nil {
		return fmt.Errorf("store the editor tunnel of machine %d: %w", machineID, err)
	}
	return nil
}
