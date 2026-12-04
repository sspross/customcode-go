package webroutes

import (
	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/web"
)

const AppPath = "/"

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+AppPath+"{$}", account.RequireSessionForPage(dependencies.Store, dependencies.Web.AppPage()))
		routes.Handle("GET "+web.StaticPrefix+"{file...}", dependencies.Web)
	})
}
