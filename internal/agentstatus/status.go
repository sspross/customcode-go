package agentstatus

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/agentstate"
	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/store"
)

type terminalRow struct {
	projectID int
	machineID int
}

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		live := storeOf(dependencies.Hub)
		return func(ctx context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			reported := live.reportedOverCurrentConnections(dependencies.Hub)
			rows, err := rowsOf(ctx, dependencies.Store, reported)
			if err != nil {
				return fmt.Errorf("agent states of the status poll: %w", err)
			}
			shownInProject := map[int][]agentstate.Shown{}
			for _, state := range reported {
				row, hasRow := rows[state.terminalID]
				if !hasRow || row.machineID != state.machineID {
					live.forget(state.machineID, state.terminalID)
					continue
				}
				status.TerminalAgentStates[strconv.FormatUint(uint64(state.terminalID), 10)] = api.AgentState(state.shown)
				shownInProject[row.projectID] = append(shownInProject[row.projectID], state.shown)
			}
			for projectID, shown := range shownInProject {
				status.ProjectAgentStates[strconv.Itoa(projectID)] = api.AgentState(agentstate.RollUp(shown))
			}
			return nil
		}
	})
}

func rowsOf(ctx context.Context, opened *store.Store, reported []reportedState) (rows map[uint32]terminalRow, err error) {
	rows = map[uint32]terminalRow{}
	if len(reported) == 0 {
		return rows, nil
	}
	terminalIDs := make([]any, 0, len(reported))
	for _, state := range reported {
		terminalIDs = append(terminalIDs, state.terminalID)
	}
	found, err := opened.DB().QueryContext(ctx,
		`SELECT terminal.id, project.id, project.machine_id FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 JOIN project ON project.id = session.project_id
		 WHERE project.machine_id IS NOT NULL AND terminal.id IN (?`+strings.Repeat(", ?", len(terminalIDs)-1)+`)`, terminalIDs...)
	if err != nil {
		return nil, fmt.Errorf("read the terminals with a reported state: %w", err)
	}
	defer func() { _ = found.Close() }()
	for found.Next() {
		var terminalID uint32
		var row terminalRow
		if err := found.Scan(&terminalID, &row.projectID, &row.machineID); err != nil {
			return nil, fmt.Errorf("read a terminal with a reported state: %w", err)
		}
		rows[terminalID] = row
	}
	if err := found.Err(); err != nil {
		return nil, fmt.Errorf("read the terminals with a reported state: %w", err)
	}
	return rows, nil
}
