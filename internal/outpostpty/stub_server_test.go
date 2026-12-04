package outpostpty_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpty"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	testWaitSeconds   = 10
	quietMilliseconds = 400
	pollMilliseconds  = 10
)

type received struct {
	message    wire.Message
	terminalID uint32
	output     []byte
}

type stubServer struct {
	t           *testing.T
	URL         string
	conn        *websocket.Conn
	ctx         context.Context
	received    chan received
	manager     *outpostpty.Manager
	connections chan accepted
	mayRedial   chan struct{}
	noticedLoss chan struct{}
}

type accepted struct {
	conn  *websocket.Conn
	hello wire.Hello
}

type machine struct {
	homeDirectory string
	environ       []string
}

func startOutpost(t *testing.T, onMachine machine) *stubServer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	server := &stubServer{
		t:           t,
		ctx:         ctx,
		connections: make(chan accepted, 1),
		mayRedial:   make(chan struct{}),
		noticedLoss: make(chan struct{}, 16),
	}
	released := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		conn.SetReadLimit(1 << 20)
		_, helloFrame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		message, err := wire.Decode(helloFrame)
		if err != nil {
			t.Errorf("decode the hello: %v", err)
			return
		}
		hello, isHello := message.(wire.Hello)
		if !isHello {
			t.Errorf("the first frame is %q, want hello", message.Type())
			return
		}
		helloOK, err := wire.Encode(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3"})
		if err != nil {
			t.Errorf("encode hello_ok: %v", err)
			return
		}
		if err := conn.Write(ctx, websocket.MessageText, helloOK); err != nil {
			return
		}
		server.connections <- accepted{conn: conn, hello: hello}
		<-released
	})
	httpServer := httptest.NewServer(mux)
	server.URL = httpServer.URL

	if onMachine.homeDirectory == "" {
		onMachine.homeDirectory = t.TempDir()
	}
	environ := append([]string{"SHELL=/bin/sh", "PATH=/usr/bin:/bin", "PS1=", "ENV="}, onMachine.environ...)
	server.manager = outpostpty.New(outpostpty.Options{
		Environ:       func() []string { return environ },
		HomeDirectory: onMachine.homeDirectory,
	})
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{httpServer.URL}, Credential: "secret-credential"},
		outpost.Options{Hostname: "laptop", Terminals: server.manager.Terminals, Sleep: server.sleepUntilRedialIsAllowed},
	)
	if err != nil {
		t.Fatal(err)
	}
	server.manager.Register(client)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	t.Cleanup(func() {
		server.manager.Close()
		cancel()
		close(released)
		<-stopped
		httpServer.CloseClientConnections()
		httpServer.Close()
	})

	server.awaitConnection()
	return server
}

func (server *stubServer) sleepUntilRedialIsAllowed(ctx context.Context, _ time.Duration) error {
	server.noticedLoss <- struct{}{}
	select {
	case <-server.mayRedial:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (server *stubServer) awaitConnection() wire.Hello {
	server.t.Helper()
	select {
	case connection := <-server.connections:
		server.conn = connection.conn
		server.received = make(chan received, 4096)
		go server.pump(server.conn, server.received)
		return connection.hello
	case <-time.After(testWaitSeconds * time.Second):
		server.t.Fatal("timed out waiting for the Outpost to connect")
		panic("unreachable")
	}
}

func (server *stubServer) disconnect() {
	server.t.Helper()
	_ = server.conn.CloseNow()
	select {
	case <-server.noticedLoss:
	case <-time.After(testWaitSeconds * time.Second):
		server.t.Fatal("timed out waiting for the Outpost to notice the lost connection")
	}
}

func (server *stubServer) reconnect() wire.Hello {
	server.t.Helper()
	select {
	case server.mayRedial <- struct{}{}:
	case <-time.After(testWaitSeconds * time.Second):
		server.t.Fatal("timed out waiting for the Outpost to notice the lost connection")
	}
	return server.awaitConnection()
}

func (server *stubServer) pump(conn *websocket.Conn, arrived chan<- received) {
	defer close(arrived)
	for {
		messageType, frame, err := conn.Read(server.ctx)
		if err != nil {
			return
		}
		if messageType == websocket.MessageBinary {
			terminalID, payload, err := wire.DecodeFrame(frame)
			if err != nil {
				server.t.Errorf("the Outpost sent a short frame")
				return
			}
			arrived <- received{terminalID: terminalID, output: payload}
			continue
		}
		message, err := wire.Decode(frame)
		if err != nil {
			server.t.Errorf("decode %s: %v", frame, err)
			return
		}
		arrived <- received{message: message}
	}
}

func (server *stubServer) send(message wire.Message) {
	server.t.Helper()
	encoded, err := wire.Encode(message)
	if err != nil {
		server.t.Fatal(err)
	}
	if err := server.conn.Write(server.ctx, websocket.MessageText, encoded); err != nil {
		server.t.Fatalf("stub server write: %v", err)
	}
}

func (server *stubServer) typeInto(terminalID uint32, text string) {
	server.t.Helper()
	if err := server.conn.Write(server.ctx, websocket.MessageBinary, wire.EncodeFrame(terminalID, []byte(text))); err != nil {
		server.t.Fatalf("stub server write: %v", err)
	}
}

func (server *stubServer) next(what string) received {
	server.t.Helper()
	select {
	case item, open := <-server.received:
		if !open {
			server.t.Fatalf("the connection ended while waiting for %s", what)
		}
		return item
	case <-time.After(testWaitSeconds * time.Second):
		server.t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func (server *stubServer) nextMessage(what string) wire.Message {
	server.t.Helper()
	for {
		item := server.next(what)
		if item.message != nil {
			return item.message
		}
	}
}

func (server *stubServer) spawn(spawn wire.Spawn) {
	server.t.Helper()
	if spawn.Cols == 0 {
		spawn.Cols, spawn.Rows = 80, 24
	}
	server.send(spawn)
	got := server.nextMessage("the spawn_result")
	want := wire.SpawnResult{TerminalID: spawn.TerminalID, OK: true}
	if got != want {
		server.t.Fatalf("got %#v, want %#v", got, want)
	}
}

func (server *stubServer) outputUntil(terminalID uint32, marker string) string {
	server.t.Helper()
	var output bytes.Buffer
	for !strings.Contains(output.String(), marker) {
		item := server.next("output containing " + strconv.Quote(marker) + " after " + strconv.Quote(output.String()))
		if item.message != nil {
			server.t.Fatalf("got %#v while waiting for output containing %q", item.message, marker)
		}
		if item.terminalID != terminalID {
			server.t.Fatalf("output for terminal %d, want %d", item.terminalID, terminalID)
		}
		output.Write(item.output)
	}
	return output.String()
}

func (server *stubServer) quietPeriod() []received {
	var arrived []received
	deadline := time.After(quietMilliseconds * time.Millisecond)
	for {
		select {
		case item, open := <-server.received:
			if !open {
				return arrived
			}
			arrived = append(arrived, item)
		case <-deadline:
			return arrived
		}
	}
}

func (server *stubServer) assertStillServing() {
	server.t.Helper()
	server.send(wire.Ping{TS: []byte("41")})
	got, isPong := server.nextMessage("the pong").(wire.Pong)
	if !isPong || string(got.TS) != "41" {
		server.t.Fatalf("got %#v, want the pong for 41", got)
	}
}

func (server *stubServer) shellPID(terminalID uint32) int {
	server.t.Helper()
	server.typeInto(terminalID, "echo pid-$$-e''nd\n")
	output := server.outputUntil(terminalID, "-end")
	_, afterPrefix, _ := strings.Cut(output[strings.LastIndex(output, "pid-"):], "pid-")
	digits, _, _ := strings.Cut(afterPrefix, "-end")
	pid, err := strconv.Atoi(digits)
	if err != nil {
		server.t.Fatalf("no shell pid in %q", output)
	}
	return pid
}

func waitUntilReaped(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	t.Fatalf("process %d is still there", pid)
}

func (server *stubServer) replay(terminalID uint32) string {
	server.t.Helper()
	server.send(wire.Attach{TerminalID: terminalID})
	var replayed bytes.Buffer
	for {
		item := server.next("the attach_done")
		if item.message == nil {
			if item.terminalID != terminalID {
				server.t.Fatalf("replay for terminal %d, want %d", item.terminalID, terminalID)
			}
			replayed.Write(item.output)
			continue
		}
		if want := (wire.AttachDone{TerminalID: terminalID}); item.message != want {
			server.t.Fatalf("got %#v, want %#v", item.message, want)
		}
		return replayed.String()
	}
}

func (server *stubServer) silenceEcho(terminalID uint32) {
	server.t.Helper()
	server.typeInto(terminalID, "stty -echo; echo ready-$((1+1))\n")
	server.outputUntil(terminalID, "ready-2\r\n")
}

func (server *stubServer) waitUntilBuffered(terminalID uint32, want string) {
	server.t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if server.manager.BufferedOutput(terminalID) == want {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	server.t.Fatalf("the Outpost buffered %q for terminal %d, want %q", server.manager.BufferedOutput(terminalID), terminalID, want)
}

func waitUntilExists(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	t.Fatalf("%s did not appear", path)
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}
