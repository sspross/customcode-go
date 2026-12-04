package outpostsocket

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		authenticate := machineOfCredential(dependencies.Store)
		routes.HandleWithoutOriginCheck("GET "+wire.OutpostPath+"{$}", http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			dependencies.Hub.ServeSocket(writer, request, authenticate)
		}))
	})
}

func machineOfCredential(opened *store.Store) outposthub.Authenticate {
	return func(ctx context.Context, hello wire.Hello) (outposthub.Machine, bool, error) {
		presentedHash := workspace.CredentialHash(hello.Credential)
		var machine outposthub.Machine
		var storedHash string
		err := opened.DB().QueryRowContext(ctx,
			`UPDATE machine SET last_seen_at = ?, outpost_version = ?, outpost_os = ?, outpost_arch = ?, outpost_hash = ?
			WHERE credential_hash = ? RETURNING id, name, credential_hash`,
			store.Timestamp(time.Now()), hello.Version, hello.OS, hello.Arch, hello.SHA256, presentedHash).Scan(&machine.ID, &machine.Name, &storedHash)
		if errors.Is(err, sql.ErrNoRows) {
			return outposthub.Machine{}, false, nil
		}
		if err != nil {
			return outposthub.Machine{}, false, fmt.Errorf("look up the machine of a credential: %w", err)
		}
		if subtle.ConstantTimeCompare([]byte(storedHash), []byte(presentedHash)) != 1 {
			return outposthub.Machine{}, false, nil
		}
		return machine, true, nil
	}
}
