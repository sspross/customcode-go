package notebook_test

import (
	"context"
	"errors"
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
	socketPath         = "/ws/notebook/"
	quietMilliseconds  = 300
	dialTimeoutSeconds = 10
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

func TestASocketIsRefusedWithoutASessionOrFromAForeignOrigin(t *testing.T) {
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)
	cases := []struct {
		name       string
		origin     string
		cookies    []*http.Cookie
		wantStatus int
	}{
		{"no session", apitest.ServerURL, nil, 401},
		{"an unknown session", apitest.ServerURL, []*http.Cookie{{Name: "sessionid", Value: "unknown"}}, 401},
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
