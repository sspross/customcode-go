package workspace

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	MachinesPath = "/api/machines"
	ProjectsPath = "/api/projects"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+MachinesPath, account.RequireSession(dependencies.Store, http.HandlerFunc(listMachines)))
		routes.Handle("GET "+ProjectsPath, account.RequireSession(dependencies.Store, http.HandlerFunc(listProjects)))
	})
}

func listMachines(writer http.ResponseWriter, _ *http.Request) {
	httpserver.WriteJSON(writer, http.StatusOK, []api.MachineOut{})
}

func listProjects(writer http.ResponseWriter, _ *http.Request) {
	httpserver.WriteJSON(writer, http.StatusOK, []api.ProjectOut{})
}
