package statuspoll

import (
	"context"
	"net/http"
	"reflect"
	"strconv"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/version"
)

const (
	Path                 = "/api/status"
	repoProjectParameter = "repo_project"
)

type Query struct {
	RepoProjectID  int
	HasRepoProject bool
}

type Contributor func(ctx context.Context, query Query, status *api.StatusOut) error

type Source func(dependencies httpserver.Dependencies) Contributor

var registeredSources []Source

func Register(source Source) {
	registeredSources = append(registeredSources, source)
}

func NewHandler(dependencies httpserver.Dependencies, sources ...Source) http.Handler {
	contributors := make([]Contributor, 0, len(sources))
	for _, source := range sources {
		contributors = append(contributors, source(dependencies))
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		query, isValid := queryOf(request)
		if !isValid {
			restrequest.WriteFindings(writer, restrequest.UnparsableInteger(restrequest.QueryLocation, repoProjectParameter))
			return
		}
		status := api.StatusOut{Version: version.Version}
		fillNilCollections(&status)
		for _, contribute := range contributors {
			if err := contribute(request.Context(), query, &status); err != nil {
				httpserver.WriteInternalError(writer, request, err)
				return
			}
		}
		fillNilCollections(&status)
		httpserver.WriteJSON(writer, http.StatusOK, status)
	})
}

func queryOf(request *http.Request) (query Query, isValid bool) {
	parameters := request.URL.Query()
	if !parameters.Has(repoProjectParameter) {
		return Query{}, true
	}
	projectID, err := strconv.Atoi(parameters.Get(repoProjectParameter))
	if err != nil {
		return Query{}, false
	}
	return Query{RepoProjectID: projectID, HasRepoProject: true}, true
}

func fillNilCollections(status *api.StatusOut) {
	fields := reflect.ValueOf(status).Elem()
	for index := range fields.NumField() {
		field := fields.Field(index)
		switch {
		case field.Kind() == reflect.Map && field.IsNil():
			field.Set(reflect.MakeMap(field.Type()))
		case field.Kind() == reflect.Slice && field.IsNil():
			field.Set(reflect.MakeSlice(field.Type(), 0, 0))
		}
	}
}
