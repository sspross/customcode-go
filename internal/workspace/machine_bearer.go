package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/sspross/customcode-go/internal/store"
)

const bearerScheme = "Bearer "

func MachineOfBearer(ctx context.Context, opened *store.Store, request *http.Request) (machineID int, known bool, err error) {
	credential, isBearer := strings.CutPrefix(request.Header.Get("Authorization"), bearerScheme)
	if !isBearer || credential == "" {
		return 0, false, nil
	}
	err = opened.DB().QueryRowContext(ctx, `SELECT id FROM machine WHERE credential_hash = ?`, CredentialHash(credential)).Scan(&machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("look up the machine of a bearer credential: %w", err)
	}
	return machineID, true, nil
}
