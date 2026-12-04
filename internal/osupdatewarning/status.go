package osupdatewarning

import (
	"context"
	"strconv"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
)

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		live := storeOf(dependencies.Hub)
		return func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			for machineID, report := range live.reportedOverCurrentConnections(dependencies.Hub) {
				if warning, warns := warningOf(report); warns {
					status.OsUpdates[strconv.Itoa(machineID)] = warning
				}
			}
			return nil
		}
	})
}

func warningOf(report wire.OSUpdates) (warning api.OsUpdatesOut, warns bool) {
	if report.PendingCount <= 0 && !report.RebootRequired {
		return api.OsUpdatesOut{}, false
	}
	packages := report.RebootRequiredPackages
	if packages == nil {
		packages = []string{}
	}
	return api.OsUpdatesOut{PendingCount: max(report.PendingCount, 0), RebootRequired: report.RebootRequired, RebootRequiredPackages: packages}, true
}
