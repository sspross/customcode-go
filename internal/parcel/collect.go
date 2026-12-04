package parcel

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/sspross/customcode-go/internal/httpserver"
)

const goneDetail = "This parcel is no longer available."

func (p parcels) download(writer http.ResponseWriter, request *http.Request) {
	parcel, payload, found := p.ledger.open(request.PathValue(parcelIDSegment))
	if !found {
		httpserver.WriteDetail(writer, http.StatusNotFound, goneDetail)
		return
	}
	defer func() { _ = payload.Close() }()
	header := writer.Header()
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": parcel.filename}))
	header.Set("Content-Type", "application/octet-stream")
	header.Set("Content-Length", strconv.FormatInt(parcel.sizeBytes, 10))
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(http.StatusOK)
	_, _ = io.Copy(writer, payload)
}

func (p parcels) dismiss(writer http.ResponseWriter, request *http.Request) {
	p.ledger.forget(request.PathValue(parcelIDSegment))
	writer.WriteHeader(http.StatusNoContent)
}
