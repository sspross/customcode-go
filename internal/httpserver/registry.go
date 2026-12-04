package httpserver

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/web"
)

type Dependencies struct {
	Store *store.Store
	URL   string
	Web   *web.Bundle
	Hub   *outposthub.Hub
}

type RouteSet func(routes *Routes, dependencies Dependencies)

type Routes struct {
	mux      *http.ServeMux
	origins  originPolicy
	patterns []string
}

var registeredRouteSets []RouteSet

func Register(routeSet RouteSet) {
	registeredRouteSets = append(registeredRouteSets, routeSet)
}

func NewHandler(dependencies Dependencies) (http.Handler, error) {
	return NewHandlerWith(dependencies, registeredRouteSets...)
}

func NewHandlerWith(dependencies Dependencies, routeSets ...RouteSet) (http.Handler, error) {
	canonical, err := CanonicalURL(dependencies.URL)
	if err != nil {
		return nil, err
	}
	dependencies.URL = canonical
	if dependencies.Web == nil {
		embedded, err := web.Embedded()
		if err != nil {
			return nil, err
		}
		dependencies.Web = embedded
	}
	if dependencies.Hub == nil {
		dependencies.Hub = outposthub.New()
	}
	routes := &Routes{mux: http.NewServeMux(), origins: originPolicy{configuredOrigin: canonical}}
	for _, routeSet := range routeSets {
		routeSet(routes, dependencies)
	}
	return routes.mux, nil
}

func RegisteredPatterns() []string {
	routes := &Routes{mux: http.NewServeMux()}
	for _, routeSet := range registeredRouteSets {
		routeSet(routes, Dependencies{Hub: outposthub.New()})
	}
	return routes.patterns
}

func (r *Routes) Handle(pattern string, handler http.Handler) {
	r.patterns = append(r.patterns, pattern)
	r.mux.Handle(pattern, r.origins.checked(handler))
}

func (r *Routes) HandleFunc(pattern string, handler http.HandlerFunc) {
	r.Handle(pattern, handler)
}

func (r *Routes) HandleWithoutOriginCheck(pattern string, handler http.Handler) {
	r.patterns = append(r.patterns, pattern)
	r.mux.Handle(pattern, handler)
}
