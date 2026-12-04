package notebook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	SocketPath               = "/ws/notebook/"
	UnauthenticatedCloseCode = 4401
	unauthenticatedReason    = "authentication required"
	frameWriteTimeoutSeconds = 30
)

func (h handlers) serveSocket(writer http.ResponseWriter, request *http.Request) {
	hasSession, err := account.HasSession(request, h.store)
	if err != nil {
		httpserver.WriteInternalError(writer, request, fmt.Errorf("read the session of a notebook socket: %w", err))
		return
	}
	var subscribed *subscription
	if hasSession {
		subscribed = h.changes.subscribe()
		defer h.changes.unsubscribe(subscribed)
	}
	connection, err := websocket.Accept(writer, request, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		return
	}
	defer func() { _ = connection.CloseNow() }()
	if !hasSession {
		_ = connection.Close(UnauthenticatedCloseCode, unauthenticatedReason)
		return
	}
	browserGone := ignoringWhatTheBrowserSends(request.Context(), connection)
	for {
		select {
		case <-browserGone.Done():
			return
		case <-subscribed.arrived:
		}
		for _, published := range subscribed.take() {
			if err := sendChange(browserGone, connection, published); err != nil {
				return
			}
		}
	}
}

func sendChange(ctx context.Context, connection *websocket.Conn, published change) error {
	frame, err := json.Marshal(published)
	if err != nil {
		return fmt.Errorf("encode notebook change: %w", err)
	}
	writing, cancel := context.WithTimeout(ctx, frameWriteTimeoutSeconds*time.Second)
	defer cancel()
	return connection.Write(writing, websocket.MessageText, frame)
}

func ignoringWhatTheBrowserSends(ctx context.Context, connection *websocket.Conn) context.Context {
	untilGone, gone := context.WithCancel(ctx)
	go func() {
		defer gone()
		for {
			if _, _, err := connection.Read(untilGone); err != nil {
				return
			}
		}
	}()
	return untilGone
}
