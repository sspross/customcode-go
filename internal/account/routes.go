package account

import "github.com/sspross/customcode-go/internal/httpserver"

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		handlers := setupHandlers{store: dependencies.Store}
		routes.HandleFunc("GET "+SetupPathPrefix+"{"+setupTokenPathValue+"}", handlers.showForm)
		routes.HandleFunc("POST "+SetupPathPrefix+"{"+setupTokenPathValue+"}", handlers.createAccount)
	})
}
