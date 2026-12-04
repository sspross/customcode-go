package rucksack

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	Path          = "/api/rucksack"
	filePath      = Path + "/config-dir/file"
	directoryPath = Path + "/config-dir/directory"
	overridePath  = Path + "/config-dir/override"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		face := handlers{config: dependencies.Config}
		for pattern, handler := range map[string]http.HandlerFunc{
			"GET " + Path:             face.list,
			"GET " + filePath:         face.readFile,
			"PUT " + filePath:         face.saveFile,
			"POST " + filePath:        face.createFile,
			"DELETE " + filePath:      face.deleteFile,
			"DELETE " + directoryPath: face.deleteDirectory,
			"POST " + overridePath:    face.override,
		} {
			routes.Handle(pattern, account.RequireSession(dependencies.Store, handler))
		}
	})
}
