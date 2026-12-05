package terminalsocket

import (
	"net/http"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
)

const terminalIDSegment = "terminal_id"

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		terminals := sockets{
			store:     dependencies.Store,
			hub:       dependencies.Hub,
			terminals: dependencies.Terminals,
			bound:     bindingsOf(dependencies.Hub),
			tokens:    dependencies.TerminalTokens,
		}
		routes.Handle("GET /ws/terminal/{"+terminalIDSegment+"}/{$}",
			account.RequireSession(dependencies.Store, http.HandlerFunc(terminals.serveViewer)))
		outposthub.Handle(dependencies.Hub, terminals.finishSpawn)
		outposthub.Handle(dependencies.Hub, terminals.endOnExit)
		dependencies.Hub.HandleFrames(terminals.feedOutput)
		dependencies.Hub.OnConnect(terminals.reattach)
		dependencies.Hub.OnDisconnect(terminals.markUnreachable)
	})
}
