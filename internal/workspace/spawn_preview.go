package workspace

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/envvars"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/spawnenv"
)

func (h handlers) appliedHarnessesOf(machineID *int) []harness.Harness {
	if h.hub == nil || machineID == nil {
		return nil
	}
	connection, connected := h.hub.Connection(*machineID)
	if !connected {
		return nil
	}
	return ConfigStates(h.hub, connection).Applied()
}

func (h handlers) previewSpawn(writer http.ResponseWriter, request *http.Request) {
	projectID, isValid := restrequest.PathID(writer, request, "project_id")
	if !isValid {
		return
	}
	project, err := projectByID(request.Context(), h.store.DB(), projectID)
	if err != nil {
		restrequest.WriteFailure(writer, request, err)
		return
	}
	maskedVariables, err := envvars.In(h.store).PreviewOverlay(request.Context(), projectID)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, api.SpawnPreviewOut{
		Dir:   project.RemoteDir,
		Env:   spawnenv.Preview(maskedVariables, h.appliedHarnessesOf(project.MachineID)),
		Shell: spawnenv.PreviewShell,
	})
}
