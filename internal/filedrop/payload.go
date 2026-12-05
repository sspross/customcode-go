package filedrop

import (
	"io"
	"net/http"
	"strconv"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/workspace"
)

const unauthenticatedDetail = "Unauthorized"

func (d drops) servePayloadOnce(writer http.ResponseWriter, request *http.Request) {
	machineID, authenticated, err := workspace.MachineOfBearer(request.Context(), d.store, request)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	if !authenticated {
		httpserver.WriteDetail(writer, http.StatusUnauthorized, unauthenticatedDetail)
		return
	}
	payload, opened := d.ledger.openPayloadOnce(request.PathValue(dropIDSegment), machineID)
	if !opened {
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
		return
	}
	defer func() { _ = payload.Close() }()
	header := writer.Header()
	header.Set("Content-Type", "application/octet-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	if info, err := payload.Stat(); err == nil {
		header.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	}
	writer.WriteHeader(http.StatusOK)
	_, _ = io.Copy(writer, payload)
}
