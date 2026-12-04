package rucksack

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/envvars"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/skillimport"
)

const (
	Path          = "/api/rucksack"
	filePath      = Path + "/config-dir/file"
	directoryPath = Path + "/config-dir/directory"
	overridePath  = Path + "/config-dir/override"

	sourceIDSegment   = "source_id"
	skillSourcesPath  = Path + "/skill-sources"
	offeredSkillsPath = skillSourcesPath + "/offered"
	skillSourcePath   = skillSourcesPath + "/{" + sourceIDSegment + "}"
	updateSourcePath  = skillSourcePath + "/update"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		face := handlers{config: dependencies.Config, skills: skillimport.NewFetcher(dependencies.Outbound),
			env: envvars.In(dependencies.Store)}
		for pattern, handler := range map[string]http.HandlerFunc{
			"GET " + Path:             face.list,
			"GET " + filePath:         face.readFile,
			"PUT " + filePath:         face.saveFile,
			"POST " + filePath:        face.createFile,
			"DELETE " + filePath:      face.deleteFile,
			"DELETE " + directoryPath: face.deleteDirectory,
			"POST " + overridePath:    face.override,

			"GET " + offeredSkillsPath:  face.offeredSkills,
			"POST " + skillSourcesPath:  face.importSkills,
			"POST " + updateSourcePath:  face.updateSkillSource,
			"DELETE " + skillSourcePath: face.removeSkillSource,

			"POST " + createEnvPath:  face.createEnvVariable,
			"PUT " + envItemPath:     face.updateEnvItem,
			"DELETE " + envItemPath:  face.deleteEnvItem,
			"PUT " + envProjectsPath: face.setEnvVariableProjects,
		} {
			routes.Handle(pattern, account.RequireSession(dependencies.Store, handler))
		}
	})
}
