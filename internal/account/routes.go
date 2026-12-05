package account

import "github.com/sspross/customcode-go/internal/httpserver"

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		handlers := setupHandlers{store: dependencies.Store, page: dependencies.Web.MustPage(setupPageBlocks)}
		routes.HandleFunc("GET "+SetupPathPrefix+"{"+setupTokenPathValue+"}", handlers.showForm)
		routes.HandleFunc("POST "+SetupPathPrefix+"{"+setupTokenPathValue+"}", handlers.createAccount)
		login := loginHandlers{store: dependencies.Store, page: dependencies.Web.MustPage(loginPageBlocks)}
		routes.HandleFunc("GET "+LoginPath+"{$}", login.showForm)
		routes.HandleFunc("POST "+LoginPath+"{$}", login.logIn)
		routes.HandleFunc("POST "+LogoutPath+"{$}", login.logOut)
	})
}
