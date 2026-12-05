package workspace

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
)

const (
	MachinesPath = "/api/machines"
	ProjectsPath = "/api/projects"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		spine := handlers{store: dependencies.Store, url: dependencies.URL, hub: dependencies.Hub, terminals: dependencies.Terminals,
			tokens: dependencies.TerminalTokens, outpostEndpoints: dependencies.OutpostEndpoints()}
		if dependencies.Hub != nil {
			reports := machineReportsOf(dependencies.Hub)
			outposthub.Handle(dependencies.Hub, reports.keep)
			dependencies.Hub.OnDisconnect(reports.forget)
			outposthub.Handle(dependencies.Hub, uninstallAnswersOf(dependencies.Hub).take)
		}
		for pattern, handler := range map[string]http.HandlerFunc{
			"GET " + MachinesPath:                                 spine.listMachines,
			"POST " + MachinesPath:                                spine.createMachine,
			"PATCH " + MachinesPath + "/{machine_id}":             spine.editMachine,
			"DELETE " + MachinesPath + "/{machine_id}":            spine.deleteMachine,
			"POST " + MachinesPath + "/{machine_id}/enroll-token": spine.mintEnrollToken,
			"GET " + ProjectsPath:                                 spine.listProjects,
			"POST " + ProjectsPath:                                spine.createProject,
			"PATCH " + ProjectsPath + "/{project_id}":             spine.editProject,
			"DELETE " + ProjectsPath + "/{project_id}":            spine.deleteProject,
			"POST " + ProjectsPath + "/{project_id}/open":         spine.openProject,
			"GET " + ProjectsPath + "/{project_id}/spawn-command": spine.previewSpawn,
			"POST /api/sessions/{session_id}/terminals":           spine.createTerminal,
			"DELETE /api/terminals/{terminal_id}":                 spine.deleteTerminal,
			"PUT /api/sessions/{session_id}/layout":               spine.saveLayout,
		} {
			routes.Handle(pattern, account.RequireSession(dependencies.Store, handler))
		}
		routes.HandleFunc("POST "+EnrollPath, spine.enroll)
	})
}
