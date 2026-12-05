package outposthub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/wire"
)

var ErrDisconnected = errors.New("outposthub: the connection of this Machine has ended")

type outboundFrame struct {
	messageType websocket.MessageType
	data        []byte
}

type OutpostBuild struct {
	Version string
	OS      string
	Arch    string
	SHA256  string
}

type Connection struct {
	machineID      int
	name           string
	outpost        OutpostBuild
	helloConfig    wire.ConfigStates
	helloTerminals []wire.HelloTerminal
	socket         *websocket.Conn
	started        time.Time
	end            context.CancelFunc

	outboxLock  sync.Mutex
	outbox      []outboundFrame
	outboxReady chan struct{}
	ended       bool

	pingLock        sync.Mutex
	unansweredPings int
	rttMilliseconds float64
	hasRTT          bool
}

func newConnection(machine Machine, hello wire.Hello, socket *websocket.Conn, started time.Time, end context.CancelFunc) *Connection {
	return &Connection{
		machineID:      machine.ID,
		name:           machine.Name,
		outpost:        OutpostBuild{Version: hello.Version, OS: hello.OS, Arch: hello.Arch, SHA256: hello.SHA256},
		helloConfig:    hello.Config,
		helloTerminals: slices.Clone(hello.Terminals),
		socket:         socket,
		started:        started,
		end:            end,
		outboxReady:    make(chan struct{}, 1),
	}
}

func (connection *Connection) MachineID() int { return connection.machineID }

func (connection *Connection) MachineName() string { return connection.name }

func (connection *Connection) Outpost() OutpostBuild { return connection.outpost }

func (connection *Connection) ConfigReportedAtHello() wire.ConfigStates {
	return maps.Clone(connection.helloConfig)
}

func (connection *Connection) TerminalsAnnouncedAtHello() []wire.HelloTerminal {
	return slices.Clone(connection.helloTerminals)
}

func (connection *Connection) RTTMilliseconds() (rttMilliseconds float64, measured bool) {
	connection.pingLock.Lock()
	defer connection.pingLock.Unlock()
	return connection.rttMilliseconds, connection.hasRTT
}

func (connection *Connection) Send(message wire.Message) error {
	encoded, err := wire.Encode(message)
	if err != nil {
		return err
	}
	return connection.enqueue(outboundFrame{messageType: websocket.MessageText, data: encoded})
}

func (connection *Connection) SendFrame(terminalID uint32, payload []byte) error {
	return connection.enqueue(outboundFrame{messageType: websocket.MessageBinary, data: wire.EncodeFrame(terminalID, payload)})
}

func (connection *Connection) enqueue(frame outboundFrame) error {
	connection.outboxLock.Lock()
	defer connection.outboxLock.Unlock()
	if connection.ended {
		return ErrDisconnected
	}
	connection.outbox = append(connection.outbox, frame)
	select {
	case connection.outboxReady <- struct{}{}:
	default:
	}
	return nil
}

func (connection *Connection) takeOutbox() []outboundFrame {
	connection.outboxLock.Lock()
	defer connection.outboxLock.Unlock()
	frames := connection.outbox
	connection.outbox = nil
	return frames
}

func (connection *Connection) refuseFurtherFrames() {
	connection.outboxLock.Lock()
	defer connection.outboxLock.Unlock()
	connection.ended = true
	connection.outbox = nil
}

func (connection *Connection) writeFramesUntil(ended, socketLifetime context.Context) error {
	for {
		select {
		case <-connection.outboxReady:
			for _, frame := range connection.takeOutbox() {
				if err := connection.socket.Write(socketLifetime, frame.messageType, frame.data); err != nil {
					return err
				}
			}
		case <-ended.Done():
			return ended.Err()
		}
	}
}

func (connection *Connection) sendPingsUntilTheyGoUnanswered(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !connection.notePingDue() {
			return
		}
		sentAtSeconds := strconv.FormatFloat(time.Since(connection.started).Seconds(), 'f', -1, 64)
		if err := connection.Send(wire.Ping{TS: json.RawMessage(sentAtSeconds)}); err != nil {
			return
		}
	}
}

func (connection *Connection) notePingDue() (stillAnswering bool) {
	connection.pingLock.Lock()
	defer connection.pingLock.Unlock()
	if connection.unansweredPings >= maxMissedPongs {
		return false
	}
	connection.unansweredPings++
	return true
}

func (hub *Hub) notePong(_ context.Context, connection *Connection, pong wire.Pong) error {
	var sentAtSeconds float64
	if err := json.Unmarshal(pong.TS, &sentAtSeconds); err != nil {
		return fmt.Errorf("pong does not echo a ping: %w", err)
	}
	sampleMilliseconds := max(0, (time.Since(connection.started).Seconds()-sentAtSeconds)*1000)
	connection.pingLock.Lock()
	defer connection.pingLock.Unlock()
	connection.unansweredPings = 0
	if connection.hasRTT {
		connection.rttMilliseconds += rttSmoothingFactor * (sampleMilliseconds - connection.rttMilliseconds)
	} else {
		connection.rttMilliseconds = sampleMilliseconds
		connection.hasRTT = true
	}
	return nil
}
