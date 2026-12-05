package notebook

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/httpserver"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		h := handlers{store: dependencies.Store, tokens: dependencies.TerminalTokens, changes: newChanges()}
		routes.Handle("GET "+SocketPath+"{$}", http.HandlerFunc(h.serveSocket))
		routes.Handle("GET /api/notebook", h.forCaller(h.list))
		routes.Handle("POST /api/notebook", h.forCaller(h.create))
		routes.Handle("POST /api/notebook/reorder", h.forCaller(h.reorder))
		routes.Handle("PUT /api/notebook/{item_id}", h.forCaller(h.update))
		routes.Handle("DELETE /api/notebook/{item_id}", h.forCaller(h.remove))
		routes.Handle("POST /api/notebook/{item_id}/toggle-done", h.forCaller(h.toggleDone))
	})
}
