package notebook_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/notebook"
)

const (
	socketPath           = "/ws/notebook/"
	unauthenticatedClose = 4401
	quietMilliseconds    = 300
	dialTimeoutSeconds   = 10
)

type dialed struct {
	connection *websocket.Conn
	status     int
	err        error
}

func dial(t *testing.T, server apitest.Server, origin string, cookies []*http.Cookie) dialed {
	t.Helper()
	listening := httptest.NewServer(server.Handler)
	t.Cleanup(listening.Close)
	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	for _, cookie := range cookies {
		header.Add("Cookie", cookie.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeoutSeconds*time.Second)
	defer cancel()
	connection, response, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(listening.URL, "http")+socketPath,
		&websocket.DialOptions{HTTPHeader: header})
	result := dialed{connection: connection, err: err}
	if response != nil {
		result.status = response.StatusCode
		if response.Body != nil {
			_ = response.Body.Close()
		}
	}
	if connection != nil {
		t.Cleanup(func() { _ = connection.CloseNow() })
	}
	return result
}

func TestALoggedInSameOriginSocketIsAcceptedAndStaysSilent(t *testing.T) {
	server := apitest.NewServer(t)

	socket := dial(t, server, apitest.ServerURL, server.LogIn(t))

	if socket.err != nil || socket.status != 101 {
		t.Fatalf("dial: status = %d, err = %v; want 101", socket.status, socket.err)
	}
	quiet, cancel := context.WithTimeout(context.Background(), quietMilliseconds*time.Millisecond)
	defer cancel()
	_, received, err := socket.connection.Read(quiet)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("read = %q, err = %v; want nothing sent until the deadline", received, err)
	}
}

func TestWhatTheBrowserSendsIsIgnoredAndTheSocketStaysOpen(t *testing.T) {
	server := apitest.NewServer(t)
	socket := dial(t, server, "http://localhost:5173", server.LogIn(t))
	if socket.err != nil {
		t.Fatalf("dial: %v", socket.err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeoutSeconds*time.Second)
	defer cancel()
	reads := socket.connection.CloseRead(ctx)

	for _, sent := range []string{`{"project_id": 1}`, "not json"} {
		if err := socket.connection.Write(ctx, websocket.MessageText, []byte(sent)); err != nil {
			t.Fatalf("write %q: %v", sent, err)
		}
	}
	if err := socket.connection.Write(ctx, websocket.MessageBinary, []byte{0, 1, 2}); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	if err := socket.connection.Ping(ctx); err != nil {
		t.Fatalf("ping after sending: %v; want the socket still served", err)
	}
	select {
	case <-reads.Done():
		t.Fatal("the server closed the socket or sent a message after the browser wrote to it")
	case <-time.After(quietMilliseconds * time.Millisecond):
	}
}

func TestASocketFromAForeignOriginIsRefusedBeforeTheUpgrade(t *testing.T) {
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)
	cases := []struct {
		name       string
		origin     string
		cookies    []*http.Cookie
		wantStatus int
	}{
		{"a foreign origin", "https://foreign.example", cookies, 403},
		{"no origin", "", cookies, 403},
	}
	for _, testCase := range cases {
		socket := dial(t, server, testCase.origin, testCase.cookies)

		if socket.err == nil || socket.status != testCase.wantStatus {
			t.Errorf("%s: status = %d, err = %v; want a refused handshake with %d",
				testCase.name, socket.status, socket.err, testCase.wantStatus)
		}
	}
}

func TestASocketWithoutASessionIsClosedWith4401(t *testing.T) {
	server := apitest.NewServer(t)
	cases := []struct {
		name    string
		cookies []*http.Cookie
	}{
		{"no session", nil},
		{"an unknown session", []*http.Cookie{{Name: "sessionid", Value: "unknown"}}},
	}
	for _, testCase := range cases {
		socket := dial(t, server, apitest.ServerURL, testCase.cookies)
		if socket.err != nil {
			t.Fatalf("%s: dial: status = %d, err = %v; want the close code to reach the browser", testCase.name, socket.status, socket.err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), dialTimeoutSeconds*time.Second)
		_, received, err := socket.connection.Read(ctx)
		cancel()

		if got := websocket.CloseStatus(err); got != unauthenticatedClose {
			t.Errorf("%s: read = %q, err = %v; want close code %d", testCase.name, received, err, unauthenticatedClose)
		}
	}
}

func (n notebook) listening() *websocket.Conn {
	n.t.Helper()
	socket := dial(n.t, n.server, apitest.ServerURL, n.cookies)
	if socket.err != nil {
		n.t.Fatalf("dial: status = %d, err = %v", socket.status, socket.err)
	}
	return socket.connection
}

func nextFrame(t *testing.T, socket *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeoutSeconds*time.Second)
	defer cancel()
	kind, frame, err := socket.Read(ctx)
	if err != nil || kind != websocket.MessageText {
		t.Fatalf("read: kind = %v, err = %v; want a text frame", kind, err)
	}
	return string(frame)
}

func assertNoFrame(t *testing.T, socket *websocket.Conn) {
	t.Helper()
	quiet, cancel := context.WithTimeout(context.Background(), quietMilliseconds*time.Millisecond)
	defer cancel()
	_, received, err := socket.Read(quiet)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("read = %q, err = %v; want no frame", received, err)
	}
}

func TestAWriteOverATerminalTokenReachesEveryOpenSocketAsOneFrameNamingItsProject(t *testing.T) {
	n := newNotebook(t)
	n.projectWithTerminal("first")
	projectID, token := n.projectWithTerminal("second")
	if projectID != 2 {
		t.Fatalf("project id = %d, want 2", projectID)
	}
	sockets := []*websocket.Conn{n.listening(), n.listening()}

	n.created(n.terminal(token), `{"type":"todo","title":"from the agent"}`)

	for index, socket := range sockets {
		if got := nextFrame(t, socket); got != `{"project_id":2}` {
			t.Errorf("socket %d: frame = %s, want %s", index, got, `{"project_id":2}`)
		}
	}
	assertNoFrame(t, sockets[0])
}

func TestEveryCommittedChangeIsOneFrameNamingTheScopeOfTheItem(t *testing.T) {
	n := newNotebook(t)
	n.projectWithTerminal("first")
	socket := n.listening()
	const inGlobal, inProject = `{"project_id":null}`, `{"project_id":1}`
	expectFrame := func(step, want string) {
		t.Helper()
		if got := nextFrame(t, socket); got != want {
			t.Fatalf("%s: frame = %s, want %s", step, got, want)
		}
	}

	global := n.created(n.browser, `{"type":"todo","title":"global todo"}`)
	expectFrame("create in the global Notebook", inGlobal)
	first := n.created(n.browser, `{"type":"todo","title":"one","project_id":1}`)
	expectFrame("create in a Project", inProject)
	second := n.created(n.browser, `{"type":"todo","title":"two","project_id":1}`)
	expectFrame("second create in a Project", inProject)

	n.must(200, n.browser("POST", reorderPath, fmt.Sprintf(`{"todo_ids":[%d,%d],"project_id":1}`, first.ID, second.ID)))
	expectFrame("reorder", inProject)
	n.must(200, n.browser("PUT", fmt.Sprintf("/api/notebook/%d", first.ID), `{"type":"prompt","title":"one","body":"text"}`))
	expectFrame("update", inProject)
	n.must(200, n.browser("POST", fmt.Sprintf("/api/notebook/%d/toggle-done", global.ID), ""))
	expectFrame("toggle", inGlobal)
	n.must(204, n.browser("DELETE", fmt.Sprintf("/api/notebook/%d", second.ID), ""))
	expectFrame("delete", inProject)
	assertNoFrame(t, socket)
}

func TestARefusedWriteAndAReadSendNoFrame(t *testing.T) {
	n := newNotebook(t)
	n.projectWithTerminal("first")
	socket := n.listening()

	n.must(422, n.browser("POST", notebookPath, `{"type":"note","title":"cut"}`))
	n.must(404, n.browser("DELETE", "/api/notebook/99", ""))
	n.must(404, n.browser("POST", "/api/notebook/99/toggle-done", ""))
	n.must(409, n.browser("POST", reorderPath, `{"todo_ids":[99],"project_id":1}`))
	n.must(200, n.browser("GET", notebookPath, ""))

	assertNoFrame(t, socket)
}

type handshakeHeldBack struct {
	http.ResponseWriter
	reached chan<- struct{}
	mayGoOn <-chan struct{}
}

func (held handshakeHeldBack) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	close(held.reached)
	<-held.mayGoOn
	return http.NewResponseController(held.ResponseWriter).Hijack()
}

func TestAChangeCommittedWhileTheHandshakeIsStillAnsweredReachesThatSocket(t *testing.T) {
	n := newNotebook(t)
	handshakeReached, handshakeMayGoOn := make(chan struct{}), make(chan struct{})
	registered := n.server.Handler
	n.server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == socketPath {
			writer = handshakeHeldBack{ResponseWriter: writer, reached: handshakeReached, mayGoOn: handshakeMayGoOn}
		}
		registered.ServeHTTP(writer, request)
	})
	opened := make(chan *websocket.Conn, 1)
	go func() {
		socket := dial(t, n.server, apitest.ServerURL, n.cookies)
		if socket.err != nil {
			t.Errorf("dial: status = %d, err = %v", socket.status, socket.err)
		}
		opened <- socket.connection
	}()
	select {
	case <-handshakeReached:
	case <-time.After(dialTimeoutSeconds * time.Second):
		t.Fatal("timed out waiting for the socket's handshake")
	}

	n.created(n.browser, `{"type":"todo","title":"committed during the handshake"}`)
	close(handshakeMayGoOn)

	socket := <-opened
	if socket == nil {
		t.FailNow()
	}
	if got, want := nextFrame(t, socket), `{"project_id":null}`; got != want {
		t.Fatalf("frame = %s, want %s", got, want)
	}
}
