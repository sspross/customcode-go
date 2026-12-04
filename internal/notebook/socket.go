package notebook

import (
	"net/http"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const SocketPath = "/ws/notebook/"

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+SocketPath+"{$}", account.RequireSession(dependencies.Store, http.HandlerFunc(serveIdleSocket)))
	})
}

func serveIdleSocket(writer http.ResponseWriter, request *http.Request) {
	connection, err := websocket.Accept(writer, request, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		return
	}
	defer func() { _ = connection.CloseNow() }()
	for {
		if _, _, err := connection.Read(request.Context()); err != nil {
			return
		}
	}
}
