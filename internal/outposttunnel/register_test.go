package outposttunnel_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outposttunnel/codestub"
	"github.com/sspross/customcode-go/internal/wire"
)

type serverSide struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
}

func connectOutpost(t *testing.T, onMachine *machine) *serverSide {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), reportWaitSeconds*time.Second)
	connections := make(chan *websocket.Conn, 1)
	released := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		if _, _, err := conn.Read(ctx); err != nil {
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
		connections <- conn
		<-released
	})
	httpServer := httptest.NewServer(mux)
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{httpServer.URL}, Credential: "secret-credential"},
		outpost.Options{Hostname: "laptop"},
	)
	if err != nil {
		t.Fatal(err)
	}
	onMachine.tunnel.Register(client)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		close(released)
		<-stopped
		httpServer.CloseClientConnections()
		httpServer.Close()
	})
	select {
	case conn := <-connections:
		return &serverSide{t: t, ctx: ctx, conn: conn}
	case <-ctx.Done():
		t.Fatal("timed out waiting for the Outpost to connect")
		panic("unreachable")
	}
}

func (server *serverSide) send(message wire.Message) {
	server.t.Helper()
	frame, err := wire.Encode(message)
	if err != nil {
		server.t.Fatal(err)
	}
	if err := server.conn.Write(server.ctx, websocket.MessageText, frame); err != nil {
		server.t.Fatalf("stub server write: %v", err)
	}
}

func (server *serverSide) expectStatus(want wire.EditorTunnelStatus) {
	server.t.Helper()
	for {
		_, frame, err := server.conn.Read(server.ctx)
		if err != nil {
			server.t.Fatalf("waiting for editor_tunnel_status %+v: %v", want, err)
		}
		message, err := wire.Decode(frame)
		if err != nil {
			server.t.Fatalf("decode %s: %v", frame, err)
		}
		if status, isStatus := message.(wire.EditorTunnelStatus); isStatus {
			if status != want {
				server.t.Fatalf("got %+v, want %+v", status, want)
			}
			return
		}
	}
}

func TestARegisteredTunnelReportsAfterHelloOKAndAppliesTheFramesOfTheServer(t *testing.T) {
	onMachine := newMachine(t).withCodeOnThePath(codestub.Stub{})
	codestub.MarkRunning(t, onMachine.dataDirectory(), tunnelName)

	server := connectOutpost(t, onMachine)
	server.expectStatus(running)

	server.send(disable)
	server.expectStatus(tunnelOff)
	server.send(enable)
	server.expectStatus(installing)
	server.expectStatus(awaitingLogin)
	server.expectStatus(running)
}
