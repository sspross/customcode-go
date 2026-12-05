package workspace

import (
	"context"
	"encoding/json"
	"fmt"
)

const noEndpointListSent = ""

func EndpointListMark(endpoints []string) string {
	mark, err := json.Marshal(endpoints)
	if err != nil {
		return noEndpointListSent
	}
	return string(mark)
}

func machinesHoldingAnOutdatedEndpointList(ctx context.Context, source queryer, currentEndpoints []string) (map[int]bool, error) {
	rows, err := source.QueryContext(ctx, "SELECT id FROM machine WHERE endpoints_sent NOT IN (?, ?)",
		noEndpointListSent, EndpointListMark(currentEndpoints))
	if err != nil {
		return nil, fmt.Errorf("machines holding an outdated endpoint list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	outdated := map[int]bool{}
	for rows.Next() {
		var machineID int
		if err := rows.Scan(&machineID); err != nil {
			return nil, fmt.Errorf("machines holding an outdated endpoint list: %w", err)
		}
		outdated[machineID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("machines holding an outdated endpoint list: %w", err)
	}
	return outdated, nil
}

func reenrollNeeded(connected, holdsAnOutdatedEndpointList bool) bool {
	return !connected && holdsAnOutdatedEndpointList
}
