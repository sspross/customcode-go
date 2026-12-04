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
		authenticate := machineOfCredential(dependencies.Store, dependencies.OutpostEndpoints())
		routes.HandleWithoutOriginCheck("GET "+wire.OutpostPath+"{$}", http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			dependencies.Hub.ServeSocket(writer, request, authenticate)
		}))
	})
}

func machineOfCredential(opened *store.Store, endpoints []string) outposthub.Authenticate {
	endpointsSent := workspace.EndpointListMark(endpoints)
	return func(ctx context.Context, hello wire.Hello) (outposthub.Machine, bool, error) {
		presentedHash := workspace.CredentialHash(hello.Credential)
		machine := outposthub.Machine{Endpoints: endpoints}
		var storedHash string
		err := opened.DB().QueryRowContext(ctx,
			`UPDATE machine SET last_seen_at = ?, outpost_version = ?, outpost_os = ?, outpost_arch = ?, outpost_hash = ?,
				endpoints_sent = ?
			WHERE credential_hash = ? RETURNING id, name, credential_hash`,
			store.Timestamp(time.Now()), hello.Version, hello.OS, hello.Arch, hello.SHA256, endpointsSent, presentedHash).Scan(&machine.ID, &machine.Name, &storedHash)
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
