package configsync

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	missingCredentialDetail = "This request needs the Machine's credential as a Bearer token."
	unknownSyncDetail       = "This Config Dir payload is not pending for this Machine."
	gzipContentType         = "application/gzip"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		pending := newPendingSyncs()
		routes.HandleFunc("GET "+wire.ConfigTarPattern, serveTar(dependencies.Store, pending))
		if dependencies.Config == nil {
			return
		}
		reconciling := &reconciler{hub: dependencies.Hub, config: dependencies.Config, pending: pending}
		dependencies.Hub.OnConnect(reconciling.reconcileOnConnect)
		dependencies.Hub.OnDisconnect(reconciling.forget)
		outposthub.Handle(dependencies.Hub, reconciling.settle)
		dependencies.Config.OnChange(reconciling.nudgeEveryConnectedMachine)
	})
}

func serveTar(opened *store.Store, pending *pendingSyncs) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		machineID, known, err := workspace.MachineOfBearer(request.Context(), opened, request)
		if err != nil {
			httpserver.WriteInternalError(writer, request, err)
			return
		}
		if !known {
			httpserver.WriteDetail(writer, http.StatusUnauthorized, missingCredentialDetail)
			return
		}
		syncID, isConfigTar := wire.SyncIDOfConfigTar(request.PathValue(wire.ConfigTarSegment))
		entry, isPending := pending.of(syncID, machineID)
		if !isConfigTar || !isPending {
			httpserver.WriteDetail(writer, http.StatusNotFound, unknownSyncDetail)
			return
		}
		headers := writer.Header()
		headers.Set("Content-Type", gzipContentType)
		headers.Set("Cache-Control", "no-store")
		_, _ = writer.Write(entry.tarBytes)
	}
}
