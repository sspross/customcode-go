package outposthub

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	maxInboundFrameBytes  = 1 << 20
	supersededReason      = "superseded"
	unauthenticatedReason = "unauthenticated"
	malformedReason       = "malformed control frame"
)

type Machine struct {
	ID        int
	Name      string
	Endpoints []string
}

type Authenticate func(ctx context.Context, hello wire.Hello) (machine Machine, accepted bool, err error)

func (hub *Hub) ServeSocket(writer http.ResponseWriter, request *http.Request, authenticate Authenticate) {
	socket, err := websocket.Accept(writer, request, nil)
	if err != nil {
		return
	}
	defer func() { _ = socket.CloseNow() }()
	socket.SetReadLimit(maxInboundFrameBytes)
	ctx := request.Context()
	hello, saidHello := hub.readHello(ctx, socket)
	if !saidHello {
		_ = socket.Close(wire.CloseUnauthenticated, unauthenticatedReason)
		return
	}
	machine, accepted, err := authenticate(ctx, hello)
	if err != nil {
		slog.ErrorContext(ctx, "outpost authentication failed", "error", err)
		_ = socket.Close(websocket.StatusInternalError, "")
		return
	}
	if !accepted {
		_ = socket.Close(wire.CloseUnauthenticated, unauthenticatedReason)
		return
	}
	hub.serve(ctx, socket, machine, hello)
}

func (hub *Hub) readHello(ctx context.Context, socket *websocket.Conn) (hello wire.Hello, saidHello bool) {
	deadlineClosed := make(chan struct{})
	deadline := time.AfterFunc(hub.timing.HelloDeadline, func() {
		defer close(deadlineClosed)
		_ = socket.Close(wire.CloseUnauthenticated, unauthenticatedReason)
	})
	messageType, frame, err := socket.Read(ctx)
	if !deadline.Stop() {
		<-deadlineClosed
		return wire.Hello{}, false
	}
	if err != nil || messageType != websocket.MessageText {
		return wire.Hello{}, false
	}
	message, err := wire.Decode(frame)
	if err != nil {
		return wire.Hello{}, false
	}
	hello, saidHello = message.(wire.Hello)
	return hello, saidHello && hello.Credential != ""
}

func (hub *Hub) serve(ctx context.Context, socket *websocket.Conn, machine Machine, hello wire.Hello) {
	connectionCtx, end := context.WithCancel(ctx)
	connection := newConnection(machine, hello, socket, hub.started, end)
	if superseded := hub.adopt(connection); superseded != nil {
		slog.InfoContext(ctx, "machine superseded: a newer outpost took the socket", "machine_id", machine.ID)
		go func() { _ = superseded.socket.Close(wire.CloseSuperseded, supersededReason) }()
	}
	_ = connection.Send(wire.HelloOK{MachineID: int64(machine.ID), Name: machine.Name, ServerVersion: version.Version, Endpoints: machine.Endpoints})
	var background sync.WaitGroup
	background.Go(func() {
		if err := connection.writeFramesUntil(connectionCtx, ctx); err != nil {
			end()
		}
	})
	background.Go(func() {
		connection.sendPingsUntilTheyGoUnanswered(connectionCtx, hub.timing.PingInterval)
		if connectionCtx.Err() == nil {
			slog.WarnContext(ctx, "machine missed its pongs; declaring the socket dead", "machine_id", machine.ID)
			end()
		}
	})
	slog.InfoContext(ctx, "outpost connected", "machine_id", machine.ID, "terminals_announced", len(hello.Terminals))
	hub.connected(connectionCtx, connection, hello)
	closeCode, closeReason := hub.readUntilClosed(connectionCtx, connection)
	connection.refuseFurtherFrames()
	if hub.release(connection) {
		hub.disconnected(connection)
	}
	end()
	background.Wait()
	slog.InfoContext(ctx, "outpost disconnected", "machine_id", machine.ID)
	if closeCode != 0 {
		_ = socket.Close(closeCode, closeReason)
	}
}

func (hub *Hub) readUntilClosed(ctx context.Context, connection *Connection) (closeCode websocket.StatusCode, closeReason string) {
	for {
		messageType, frame, err := connection.socket.Read(ctx)
		if err != nil {
			return 0, ""
		}
		if messageType == websocket.MessageBinary {
			hub.dispatchFrame(ctx, connection, frame)
			continue
		}
		message, err := wire.Decode(frame)
		switch {
		case errors.Is(err, wire.ErrInvalidMessage):
			slog.WarnContext(ctx, "control message does not fit its type", "machine_id", connection.machineID, "error", err)
		case err != nil:
			slog.WarnContext(ctx, "malformed control frame; closing connection", "machine_id", connection.machineID)
			return websocket.StatusUnsupportedData, malformedReason
		default:
			hub.dispatch(ctx, connection, message)
		}
	}
}
