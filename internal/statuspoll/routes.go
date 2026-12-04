package statuspoll

import (
	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+Path, account.RequireSession(dependencies.Store, NewHandler(dependencies, registeredSources...)))
	})
}
