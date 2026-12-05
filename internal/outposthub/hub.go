package outposthub

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	helloDeadlineSeconds = 5
	pingIntervalSeconds  = 15
	maxMissedPongs       = 2
	rttSmoothingFactor   = 0.3
)

type Timing struct {
	HelloDeadline time.Duration
	PingInterval  time.Duration
}

type Handler func(ctx context.Context, connection *Connection, message wire.Message) error

type FrameHandler func(ctx context.Context, connection *Connection, terminalID uint32, payload []byte) error

type ConnectHook func(ctx context.Context, connection *Connection, hello wire.Hello)

type DisconnectHook func(connection *Connection)

type Hub struct {
	timing  Timing
	started time.Time

	lock            sync.RWMutex
	connections     map[int]*Connection
	handlers        map[string]Handler
	frameHandler    FrameHandler
	connectHooks    []ConnectHook
	disconnectHooks []DisconnectHook
}

func New() *Hub {
	return NewWithTiming(Timing{})
}

func NewWithTiming(timing Timing) *Hub {
	if timing.HelloDeadline <= 0 {
		timing.HelloDeadline = helloDeadlineSeconds * time.Second
	}
	if timing.PingInterval <= 0 {
		timing.PingInterval = pingIntervalSeconds * time.Second
	}
	hub := &Hub{
		timing:      timing,
		started:     time.Now(),
		connections: map[int]*Connection{},
		handlers:    map[string]Handler{},
	}
	Handle(hub, hub.notePong)
	return hub
}

func Handle[M wire.Message](hub *Hub, handler func(ctx context.Context, connection *Connection, message M) error) {
	var zero M
	typeName := zero.Type()
	hub.HandleType(typeName, func(ctx context.Context, connection *Connection, message wire.Message) error {
		typed, fits := message.(M)
		if !fits {
			return fmt.Errorf("outposthub: handler of %q got a %T", typeName, message)
		}
		return handler(ctx, connection, typed)
	})
}

func (hub *Hub) HandleType(typeName string, handler Handler) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	if _, taken := hub.handlers[typeName]; taken {
		panic(fmt.Sprintf("outposthub: control type %q already has a handler", typeName))
	}
	hub.handlers[typeName] = handler
}

func (hub *Hub) HandleFrames(handler FrameHandler) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	if hub.frameHandler != nil {
		panic("outposthub: binary frames already have a handler")
	}
	hub.frameHandler = handler
}

func (hub *Hub) OnConnect(hook ConnectHook) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	hub.connectHooks = append(hub.connectHooks, hook)
}

func (hub *Hub) OnDisconnect(hook DisconnectHook) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	hub.disconnectHooks = append(hub.disconnectHooks, hook)
}

func (hub *Hub) Connection(machineID int) (*Connection, bool) {
	hub.lock.RLock()
	defer hub.lock.RUnlock()
	connection, connected := hub.connections[machineID]
	return connection, connected
}

func (hub *Hub) Connections() []*Connection {
	hub.lock.RLock()
	defer hub.lock.RUnlock()
	connections := make([]*Connection, 0, len(hub.connections))
	for _, machineID := range slices.Sorted(maps.Keys(hub.connections)) {
		connections = append(connections, hub.connections[machineID])
	}
	return connections
}

func (hub *Hub) adopt(connection *Connection) (superseded *Connection) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	superseded = hub.connections[connection.machineID]
	hub.connections[connection.machineID] = connection
	return superseded
}

func (hub *Hub) release(connection *Connection) (wasCurrent bool) {
	hub.lock.Lock()
	defer hub.lock.Unlock()
	if hub.connections[connection.machineID] != connection {
		return false
	}
	delete(hub.connections, connection.machineID)
	return true
}

func (hub *Hub) isCurrent(connection *Connection) bool {
	current, _ := hub.Connection(connection.machineID)
	return current == connection
}

func (hub *Hub) dispatch(ctx context.Context, connection *Connection, message wire.Message) {
	if !hub.isCurrent(connection) {
		return
	}
	hub.lock.RLock()
	handler, handled := hub.handlers[message.Type()]
	hub.lock.RUnlock()
	if !handled {
		slog.DebugContext(ctx, "ignoring control message", "type", message.Type(), "machine_id", connection.machineID)
		return
	}
	if err := callSurvivingAPanic(func() error { return handler(ctx, connection, message) }); err != nil {
		slog.ErrorContext(ctx, "control message failed", "type", message.Type(), "machine_id", connection.machineID, "error", err)
	}
}

func (hub *Hub) dispatchFrame(ctx context.Context, connection *Connection, frame []byte) {
	if !hub.isCurrent(connection) {
		return
	}
	terminalID, payload, err := wire.DecodeFrame(frame)
	if err != nil {
		return
	}
	hub.lock.RLock()
	handler := hub.frameHandler
	hub.lock.RUnlock()
	if handler == nil {
		return
	}
	if err := callSurvivingAPanic(func() error { return handler(ctx, connection, terminalID, payload) }); err != nil {
		slog.ErrorContext(ctx, "binary frame failed", "terminal_id", terminalID, "machine_id", connection.machineID, "error", err)
	}
}

func (hub *Hub) connected(ctx context.Context, connection *Connection, hello wire.Hello) {
	hub.lock.RLock()
	hooks := append([]ConnectHook(nil), hub.connectHooks...)
	hub.lock.RUnlock()
	for _, hook := range hooks {
		if err := callSurvivingAPanic(func() error { hook(ctx, connection, hello); return nil }); err != nil {
			slog.ErrorContext(ctx, "connect hook failed", "machine_id", connection.machineID, "error", err)
		}
	}
}

func (hub *Hub) disconnected(connection *Connection) {
	hub.lock.RLock()
	hooks := append([]DisconnectHook(nil), hub.disconnectHooks...)
	hub.lock.RUnlock()
	for _, hook := range hooks {
		if err := callSurvivingAPanic(func() error { hook(connection); return nil }); err != nil {
			slog.Error("disconnect hook failed", "machine_id", connection.machineID, "error", err)
		}
	}
}

func callSurvivingAPanic(call func() error) (err error) {
	defer func() {
		if crash := recover(); crash != nil {
			err = fmt.Errorf("panic: %v", crash)
		}
	}()
	return call()
}
