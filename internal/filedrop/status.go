package filedrop

import (
	"context"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		held := ledgerOf(dependencies.Hub)
		return func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			for dropID, dropped := range held.listed() {
				path, failure := dropped.path, dropped.failure
				status.Drops[dropID] = api.DropStatusOut{
					State: dropped.state, TerminalID: dropped.terminalID, Path: &path, Error: &failure, UpdatedAt: dropped.updatedAt.UTC(),
				}
			}
			return nil
		}
	})
}
