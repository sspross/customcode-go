package fakeoutpost

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	quietMilliseconds    = 300
	waitSeconds          = 5
	maxInboundFrameBytes = 1 << 20
	inboxFrames          = 1024
)

type Machine struct {
	ID         int
	Name       string
	Credential string
}

type Frame struct {
	TerminalID uint32
	Payload    []byte
}

type Outpost struct {
	t             *testing.T
	socket        *websocket.Conn
	ctx           context.Context
	messages      chan wire.Message
	frames        chan Frame
	closed        chan struct{}
	closeCode     websocket.StatusCode
	ignoringPings atomic.Bool

	ignoringUninstall atomic.Bool
}

func Listen(t *testing.T, server apitest.Server) (endpoint string) {
	t.Helper()
	listener := httptest.NewServer(server.Handler)
	t.Cleanup(listener.Close)
	return listener.URL
}

func Enroll(t *testing.T, server apitest.Server, cookies []*http.Cookie, name string) Machine {
	t.Helper()
	var created struct {
		MachineID   int    `json:"machine_id"`
		EnrollToken string `json:"enroll_token"`
	}
	sendInto(t, server, workspace.MachinesPath, map[string]string{"name": name}, &created, cookies...)
	var enrolled struct {
		Credential string `json:"credential"`
	}
	sendInto(t, server, workspace.EnrollPath, map[string]string{"token": created.EnrollToken, "hostname": name}, &enrolled)
	return Machine{ID: created.MachineID, Name: name, Credential: enrolled.Credential}
}

func sendInto(t *testing.T, server apitest.Server, path string, body, answerBody any, cookies ...*http.Cookie) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	answer := server.Send(http.MethodPost, path, string(encoded), cookies...)
	if answer.Status != http.StatusCreated {
		t.Fatalf("POST %s: status = %d, body = %s", path, answer.Status, answer.Body)
	}
	if err := json.Unmarshal([]byte(answer.Body), answerBody); err != nil {
		t.Fatalf("POST %s answered %s: %v", path, answer.Body, err)
	}
}

func Dial(t *testing.T, endpoint string) *Outpost {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	socketURL := "ws" + strings.TrimPrefix(endpoint, "http") + wire.OutpostPath
	socket, _, err := websocket.Dial(ctx, socketURL, nil) //nolint:bodyclose // the library closes the handshake body
	if err != nil {
		cancel()
		t.Fatalf("dial %s: %v", socketURL, err)
	}
	socket.SetReadLimit(maxInboundFrameBytes)
	outpost := &Outpost{
		t:        t,
		socket:   socket,
		ctx:      ctx,
		messages: make(chan wire.Message, inboxFrames),
		frames:   make(chan Frame, inboxFrames),
		closed:   make(chan struct{}),
	}
	go outpost.read()
	t.Cleanup(func() {
		cancel()
		_ = socket.CloseNow()
		<-outpost.closed
	})
	return outpost
}

func Connect(t *testing.T, endpoint string, machine Machine, terminals ...wire.HelloTerminal) *Outpost {
	t.Helper()
	return ConnectReporting(t, endpoint, machine, nil, terminals...)
}

func ConnectReporting(t *testing.T, endpoint string, machine Machine, config wire.ConfigStates, terminals ...wire.HelloTerminal) *Outpost {
	t.Helper()
	outpost := Dial(t, endpoint)
	outpost.Send(wire.Hello{
		Credential: machine.Credential,
		Hostname:   machine.Name,
		Terminals:  terminals,
		Config:     config,
		Version:    version.Version,
		OS:         "linux",
		Arch:       "amd64",
	})
	first := outpost.Next()
	if _, isHelloOK := first.(wire.HelloOK); !isHelloOK {
		t.Fatalf("first frame after hello = %#v; want hello_ok", first)
	}
	return outpost
}

func (outpost *Outpost) read() {
	defer close(outpost.closed)
	for {
		messageType, data, err := outpost.socket.Read(outpost.ctx)
		if err != nil {
			outpost.closeCode = websocket.CloseStatus(err)
			return
		}
		if messageType == websocket.MessageBinary {
			terminalID, payload, err := wire.DecodeFrame(data)
			if err != nil {
				outpost.t.Errorf("fake outpost got a short binary frame: %v", err)
				continue
			}
			outpost.frames <- Frame{TerminalID: terminalID, Payload: payload}
			continue
		}
		message, err := wire.Decode(data)
		if err != nil {
			outpost.t.Errorf("fake outpost got the control frame %s: %v", data, err)
			continue
		}
		if ping, isPing := message.(wire.Ping); isPing {
			if !outpost.ignoringPings.Load() {
				outpost.write(websocket.MessageText, mustEncode(wire.Pong(ping)))
			}
			continue
		}
		if _, isUninstall := message.(wire.Uninstall); isUninstall && !outpost.ignoringUninstall.Load() {
			outpost.write(websocket.MessageText, mustEncode(wire.UninstallStarted{}))
		}
		outpost.messages <- message
	}
}

func mustEncode(message wire.Message) []byte {
	encoded, err := wire.Encode(message)
	if err != nil {
		panic(fmt.Sprintf("fake outpost encode: %v", err))
	}
	return encoded
}

func (outpost *Outpost) write(messageType websocket.MessageType, data []byte) {
	if err := outpost.socket.Write(outpost.ctx, messageType, data); err != nil && outpost.ctx.Err() == nil {
		outpost.t.Logf("fake outpost write: %v", err)
	}
}

func (outpost *Outpost) IgnorePings() {
	outpost.ignoringPings.Store(true)
}

func (outpost *Outpost) IgnoreUninstall() {
	outpost.ignoringUninstall.Store(true)
}

func (outpost *Outpost) Send(message wire.Message) {
	outpost.write(websocket.MessageText, mustEncode(message))
}

func (outpost *Outpost) SendText(text string) {
	outpost.write(websocket.MessageText, []byte(text))
}

func (outpost *Outpost) SendBinary(data []byte) {
	outpost.write(websocket.MessageBinary, data)
}

func (outpost *Outpost) SendFrame(terminalID uint32, payload []byte) {
	outpost.SendBinary(wire.EncodeFrame(terminalID, payload))
}

func (outpost *Outpost) Next() wire.Message {
	outpost.t.Helper()
	select {
	case message := <-outpost.messages:
		return message
	case <-outpost.closed:
		select {
		case message := <-outpost.messages:
			return message
		default:
		}
		outpost.t.Fatalf("the server closed the socket with %d while a control message was expected", outpost.closeCode)
	case <-time.After(waitSeconds * time.Second):
		outpost.t.Fatal("timed out waiting for a control message from the server")
	}
	return nil
}

func (outpost *Outpost) ExpectNothing() {
	outpost.t.Helper()
	select {
	case message := <-outpost.messages:
		outpost.t.Fatalf("the server sent %#v; want no control message", message)
	case <-time.After(quietMilliseconds * time.Millisecond):
	}
}

func (outpost *Outpost) NextFrame() Frame {
	outpost.t.Helper()
	select {
	case frame := <-outpost.frames:
		return frame
	case <-time.After(waitSeconds * time.Second):
		outpost.t.Fatal("timed out waiting for a binary frame from the server")
	}
	return Frame{}
}

func (outpost *Outpost) CloseCode() int {
	outpost.t.Helper()
	select {
	case <-outpost.closed:
		return int(outpost.closeCode)
	case <-time.After(waitSeconds * time.Second):
		outpost.t.Fatal("timed out waiting for the server to close the socket")
	}
	return 0
}

func (outpost *Outpost) Disconnect() {
	_ = outpost.socket.Close(websocket.StatusNormalClosure, "")
}
