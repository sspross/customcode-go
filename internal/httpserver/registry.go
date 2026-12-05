package httpserver

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/settingsguard"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/web"
)

type Dependencies struct {
	Store      *store.Store
	URL        string
	OutpostURL string
	Web        *web.Bundle
	Hub        *outposthub.Hub
	Config     *configstore.Store

	Outbound *http.Client

	Terminals      *terminal.Registry
	TerminalTokens *terminaltoken.Index

	DataDirectory string
	DropDirectory string
}

func (d Dependencies) OutpostEndpoints() []string {
	if d.OutpostURL != "" {
		return []string{d.OutpostURL}
	}
	return []string{d.URL}
}

func NewOutboundClient() (*http.Client, error) {
	gate, err := outbound.NewGate(outbound.Server)
	if err != nil {
		return nil, err
	}
	return gate.HTTPClient(), nil
}

func NewConfigStore(opened *store.Store) *configstore.Store {
	config := configstore.New(opened)
	config.GuardContent(settingsguard.ContentError)
	return config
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
	if dependencies.OutpostURL != "" {
		if dependencies.OutpostURL, err = CanonicalURL(dependencies.OutpostURL); err != nil {
			return nil, err
		}
	}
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
	if dependencies.Terminals == nil {
		dependencies.Terminals = terminal.NewRegistry()
	}
	if dependencies.TerminalTokens == nil {
		dependencies.TerminalTokens = terminaltoken.NewIndex()
	}
	if dependencies.Config == nil && dependencies.Store != nil {
		dependencies.Config = NewConfigStore(dependencies.Store)
	}
	if dependencies.Outbound == nil {
		gated, err := NewOutboundClient()
		if err != nil {
			return nil, err
		}
		dependencies.Outbound = gated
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
		routeSet(routes, Dependencies{Hub: outposthub.New(), Terminals: terminal.NewRegistry(), TerminalTokens: terminaltoken.NewIndex()})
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
