package outpostconfig_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostconfig"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	machineCredential = "secret-credential"
	waitSeconds       = 10
)

func TestASyncFromTheServerIsAppliedAnsweredAndFollowedByAToolsReport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	defer cancel()
	tarBytes := payloadTar(t, firstHash, file("AGENTS.md", "carried"))
	received := make(chan wire.Message, 3)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+wire.ConfigTarPath(syncID), func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+machineCredential {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = writer.Write(tarBytes)
	})
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		for sent := false; ; {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			message, err := wire.Decode(frame)
			if err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			received <- message
			if sent {
				continue
			}
			sent = true
			for _, reply := range []wire.Message{
				wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3"},
				wire.Sync{SyncID: syncID, Harness: "pi", URL: wire.ConfigTarPath(syncID)},
			} {
				encoded, err := wire.Encode(reply)
				if err != nil {
					t.Errorf("encode: %v", err)
					return
				}
				if err := conn.Write(ctx, websocket.MessageText, encoded); err != nil {
					return
				}
			}
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	defer server.CloseClientConnections()

	applier := outpostconfig.New(outpostconfig.Options{HomeDirectory: home})
	client, err := outpost.New(outpost.Config{Endpoints: []string{server.URL}, Credential: machineCredential}, outpost.Options{
		Hostname: "laptop",
		Config:   applier.States,
	})
	if err != nil {
		t.Fatal(err)
	}
	applier.Register(client, func(ctx context.Context, session *outpost.Session) {
		_ = session.Send(ctx, wire.Tools{Config: applier.States()})
	})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	defer func() {
		cancel()
		<-stopped
	}()

	next := func(what string) wire.Message {
		t.Helper()
		select {
		case message := <-received:
			return message
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", what)
			return nil
		}
	}
	hello, isHello := next("the hello").(wire.Hello)
	if !isHello {
		t.Fatal("the first message is not the hello")
	}
	if len(hello.Config) != 5 {
		t.Errorf("hello.config = %+v; want one state per Harness", hello.Config)
	}
	assertState(t, hello.Config, "pi", nil, nil)
	if result, want := next("the sync result"), (wire.SyncResult{SyncID: syncID, Harness: "pi", OK: true}); result != want {
		t.Fatalf("got %+v; want %+v", result, want)
	}
	tools, isTools := next("the tools report").(wire.Tools)
	if !isTools {
		t.Fatal("the message after the sync result is not a tools report")
	}
	assertState(t, tools.Config, "pi", text(firstHash), nil)
}
