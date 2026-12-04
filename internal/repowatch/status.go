package repowatch

import (
	"context"
	"fmt"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/store"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		watching := watcherOf(dependencies.Hub)
		return func(ctx context.Context, query statuspoll.Query, status *api.StatusOut) error {
			if query.HasRepoProject {
				if err := watching.askIfDue(ctx, dependencies.Store, query.RepoProjectID); err != nil {
					return fmt.Errorf("repo status of the status poll: %w", err)
				}
			}
			statuses := watching.readings.Statuses()
			if len(statuses) == 0 {
				return nil
			}
			existing, err := projectIDs(ctx, dependencies.Store)
			if err != nil {
				return fmt.Errorf("repo status of the status poll: %w", err)
			}
			for projectID, repo := range statuses {
				if !existing[projectID] {
					watching.readings.Forget(projectID)
					continue
				}
				status.Repos[strconv.Itoa(projectID)] = repo
			}
			return nil
		}
	})
}

func projectIDs(ctx context.Context, opened *store.Store) (existing map[int]bool, err error) {
	rows, err := opened.DB().QueryContext(ctx, "SELECT id FROM project")
	if err != nil {
		return nil, fmt.Errorf("read the project ids: %w", err)
	}
	defer func() { _ = rows.Close() }()
	existing = map[int]bool{}
	for rows.Next() {
		var projectID int
		if err := rows.Scan(&projectID); err != nil {
			return nil, fmt.Errorf("read a project id: %w", err)
		}
		existing[projectID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the project ids: %w", err)
	}
	return existing, nil
}
