package terminalsocket

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		terminals := sockets{
			store:     dependencies.Store,
			hub:       dependencies.Hub,
			terminals: dependencies.Terminals,
			bound:     bindingsOf(dependencies.Hub),
		}
		return func(ctx context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			projectIDs, err := terminals.projectsWithALiveShell(ctx)
			if err != nil {
				return fmt.Errorf("presence of the status poll: %w", err)
			}
			status.Projects = projectIDs
			return nil
		}
	})
}

func (s sockets) liveTerminalIDs() []any {
	var live []any
	for terminalID, machineID := range s.bound.all() {
		if _, connected := s.hub.Connection(machineID); !connected {
			continue
		}
		if runtime, held := s.terminals.Get(int(terminalID)); held && runtime.Live() {
			live = append(live, terminalID)
		}
	}
	return live
}

func (s sockets) projectsWithALiveShell(ctx context.Context) (projectIDs []int, err error) {
	projectIDs = []int{}
	live := s.liveTerminalIDs()
	if len(live) == 0 {
		return projectIDs, nil
	}
	rows, err := s.store.DB().QueryContext(ctx,
		`SELECT DISTINCT session.project_id FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 WHERE terminal.id IN (?`+strings.Repeat(", ?", len(live)-1)+`)`, live...)
	if err != nil {
		return nil, fmt.Errorf("read the projects of the live terminals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var projectID int
		if err := rows.Scan(&projectID); err != nil {
			return nil, fmt.Errorf("read a project of the live terminals: %w", err)
		}
		projectIDs = append(projectIDs, projectID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the projects of the live terminals: %w", err)
	}
	slices.Sort(projectIDs)
	return projectIDs, nil
}
