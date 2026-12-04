package account

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	MePath              = "/api/me"
	serverRunTokenBytes = 16
)

var serverRunToken = newServerRunToken()

func newServerRunToken() string {
	random := make([]byte, serverRunTokenBytes)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random)
}

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+MePath, RequireSession(dependencies.Store, meHandler(dependencies.Store)))
	})
}

func Username(ctx context.Context, opened *store.Store) (string, error) {
	var username string
	err := opened.DB().QueryRowContext(ctx, "SELECT username FROM account WHERE id = ?", onlyAccountID).Scan(&username)
	if err != nil {
		return "", fmt.Errorf("read account: %w", err)
	}
	return username, nil
}

func meHandler(opened *store.Store) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, err := Username(request.Context(), opened)
		if err != nil {
			httpserver.WriteInternalError(writer, request, err)
			return
		}
		httpserver.WriteJSON(writer, http.StatusOK, api.MeOut{Username: username, ServerRunToken: serverRunToken})
	})
}
