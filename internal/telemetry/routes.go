package telemetry

import (
	"github.com/sspross/customcode-go/internal/httpserver"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("POST "+Path, ingest(dependencies.TerminalTokens, snapshotsOf(dependencies.TerminalTokens)))
	})
}
