package filedrop

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	bearerPrefix          = "Bearer "
	unauthenticatedDetail = "Unauthorized"
)

func (d drops) servePayloadOnce(writer http.ResponseWriter, request *http.Request) {
	machineID, authenticated, err := d.machineOfBearer(request.Context(), request.Header.Get("Authorization"))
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

func (d drops) machineOfBearer(ctx context.Context, authorization string) (machineID int, authenticated bool, err error) {
	credential, isBearer := strings.CutPrefix(authorization, bearerPrefix)
	if !isBearer || credential == "" {
		return 0, false, nil
	}
	err = d.store.DB().QueryRowContext(ctx,
		"SELECT id FROM machine WHERE credential_hash = ?", workspace.CredentialHash(credential)).Scan(&machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("look up the machine of a credential: %w", err)
	}
	return machineID, true, nil
}
