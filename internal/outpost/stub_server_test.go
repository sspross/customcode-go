package outpost_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	testCredential   = "secret-credential"
	testWaitSeconds  = 5
	supersededReason = "superseded"
)

type stubConnection struct {
	t          *testing.T
	conn       *websocket.Conn
	ctx        context.Context
	HelloFrame []byte
	Hello      wire.Hello
}

func (connection *stubConnection) testIsRunning() bool {
	return connection.ctx.Err() == nil
}

func deliverWhileTheTestRuns[T any](connection *stubConnection, channel chan<- T, value T) {
	select {
	case channel <- value:
	case <-connection.ctx.Done():
	}
}

func (connection *stubConnection) sendText(text string) {
	connection.t.Helper()
	if err := connection.conn.Write(connection.ctx, websocket.MessageText, []byte(text)); err != nil && connection.testIsRunning() {
		connection.t.Errorf("stub server write: %v", err)
	}
}

func (connection *stubConnection) send(message wire.Message) {
	connection.t.Helper()
	encoded, err := wire.Encode(message)
	if err != nil {
		connection.t.Errorf("stub server encode: %v", err)
		return
	}
	connection.sendText(string(encoded))
}

func (connection *stubConnection) sendBinary(frame []byte) {
	connection.t.Helper()
	if err := connection.conn.Write(connection.ctx, websocket.MessageBinary, frame); err != nil && connection.testIsRunning() {
		connection.t.Errorf("stub server write: %v", err)
	}
}

func (connection *stubConnection) read() (websocket.MessageType, []byte, error) {
	return connection.conn.Read(connection.ctx)
}

func (connection *stubConnection) readText() string {
	connection.t.Helper()
	messageType, data, err := connection.read()
	if err != nil {
		if connection.testIsRunning() {
			connection.t.Errorf("stub server read: %v", err)
		}
		return ""
	}
	if messageType != websocket.MessageText {
		connection.t.Errorf("stub server read a binary frame, want text")
	}
	return string(data)
}

func (connection *stubConnection) waitUntilClosed() {
	for {
		if _, _, err := connection.read(); err != nil {
			return
		}
	}
}

func (connection *stubConnection) closeWith(code int, reason string) {
	_ = connection.conn.Close(websocket.StatusCode(code), reason)
}

type stubServer struct {
	URL string
}

func startStubServer(t *testing.T, afterHello func(connection *stubConnection)) *stubServer {
	t.Helper()
	return startRawStubServer(t, func(connection *stubConnection) {
		connection.send(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3"})
		afterHello(connection)
	})
}

func startRawStubServer(t *testing.T, afterHelloFrame func(connection *stubConnection)) *stubServer {
	t.Helper()
	ctx := t.Context()
	var admission sync.Mutex
	var connections sync.WaitGroup
	stopped := false
	mux := http.NewServeMux()
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		admission.Lock()
		if stopped {
			admission.Unlock()
			return
		}
		connections.Add(1)
		admission.Unlock()
		defer connections.Done()
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		connection := &stubConnection{t: t, conn: conn, ctx: ctx}
		messageType, frame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if messageType != websocket.MessageText {
			t.Errorf("the first frame is binary, want the hello")
			return
		}
		message, err := wire.Decode(frame)
		if err != nil {
			t.Errorf("decode the first frame: %v", err)
			return
		}
		hello, isHello := message.(wire.Hello)
		if !isHello {
			t.Errorf("the first frame is %q, want hello", message.Type())
			return
		}
		connection.HelloFrame = frame
		connection.Hello = hello
		afterHelloFrame(connection)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		admission.Lock()
		stopped = true
		admission.Unlock()
		server.CloseClientConnections()
		connections.Wait()
		server.Close()
	})
	return &stubServer{URL: server.URL}
}

func refusedEndpoint(t *testing.T) string {
	t.Helper()
	boundButNotListening, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(boundButNotListening) })
	if err := syscall.Bind(boundButNotListening, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	bound, err := syscall.Getsockname(boundButNotListening)
	if err != nil {
		t.Fatal(err)
	}
	address, isIPv4 := bound.(*syscall.SockaddrInet4)
	if !isIPv4 {
		t.Fatalf("bound to %T, want an IPv4 address", bound)
	}
	return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(address.Port))
}

type recordedSleeps struct {
	delays chan time.Duration
}

func newRecordedSleeps() *recordedSleeps {
	return &recordedSleeps{delays: make(chan time.Duration)}
}

func (sleeps *recordedSleeps) sleep(ctx context.Context, delay time.Duration) error {
	select {
	case sleeps.delays <- delay:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func redialAtOnce(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

func (sleeps *recordedSleeps) next(t *testing.T) time.Duration {
	t.Helper()
	return receive(t, sleeps.delays, "a sleep between dials")
}

func receive[T any](t *testing.T, channel <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(testWaitSeconds * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func upperBoundJitter(_, high time.Duration) time.Duration { return high }

func newClient(t *testing.T, endpoints []string, options outpost.Options) *outpost.Client {
	t.Helper()
	if options.Hostname == "" {
		options.Hostname = "laptop"
	}
	client, err := outpost.New(outpost.Config{Endpoints: endpoints, Credential: testCredential}, options)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func runInBackground(t *testing.T, client *outpost.Client) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = client.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		receive(t, finished, "the client to stop")
	})
}
