package repostatus_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const testWaitSeconds = 10

type serverSide struct {
	t    *testing.T
	ctx  context.Context
	conn *websocket.Conn
}

func connectOutpost(t *testing.T, onMachine *machine) *serverSide {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWaitSeconds*time.Second)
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
	onMachine.collector().Register(client)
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

func (server *serverSide) sendText(frame string) {
	server.t.Helper()
	if err := server.conn.Write(server.ctx, websocket.MessageText, []byte(frame)); err != nil {
		server.t.Fatalf("stub server write: %v", err)
	}
}

func (server *serverSide) nextResult() wire.RepoStatusResult {
	server.t.Helper()
	for {
		_, frame, err := server.conn.Read(server.ctx)
		if err != nil {
			server.t.Fatalf("waiting for repo_status_result: %v", err)
		}
		message, err := wire.Decode(frame)
		if err != nil {
			server.t.Fatalf("decode %s: %v", frame, err)
		}
		if result, isResult := message.(wire.RepoStatusResult); isResult {
			return result
		}
	}
}

func TestARepoStatusRequestIsAnsweredOverTheConnection(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + searchCounts)
	server := connectOutpost(t, machine)

	server.sendText(`{"type":"repo_status","request_id":"request-9","dir":"~/projects/demo","include_github":true}`)
	result := server.nextResult()

	if !result.OK || result.RequestID != "request-9" || result.AbsoluteDir != directory {
		t.Fatalf("result = %+v; want request-9 answered for %s", result, directory)
	}
	if result.Git == nil || value(result.Git.Branch) != "main" || result.GitHub == nil || count(result.GitHub.OpenIssues) != 12 {
		t.Fatalf("git = %+v, github = %+v; want both parts filled", result.Git, result.GitHub)
	}
}

func TestARefusedRequestIsAnsweredWithItsErrorAndTheNextOneStillWorks(t *testing.T) {
	machine := newMachine(t)
	machine.repositoryWithoutOrigin()
	server := connectOutpost(t, machine)

	server.sendText(`{"type":"repo_status","request_id":"request-1","dir":"","include_github":false}`)
	refused := server.nextResult()
	server.sendText(`{"type":"repo_status","request_id":"request-2","dir":"~/projects/solo","include_github":false}`)
	collected := server.nextResult()

	if refused.OK || refused.RequestID != "request-1" || refused.Error == "" {
		t.Fatalf("refused = %+v; want ok false with an error", refused)
	}
	if !collected.OK || collected.RequestID != "request-2" || !collected.Git.IsRepo {
		t.Fatalf("collected = %+v; want request-2 answered", collected)
	}
}

func TestACommandSentOnTheWireIsNeverRun(t *testing.T) {
	machine := newMachine(t)
	machine.cloneOfGitHub()
	calls := machine.gh(authenticated + noPullRequest + searchCounts)
	planted := filepath.Join(machine.home, "planted")
	server := connectOutpost(t, machine)

	server.sendText(`{"type":"repo_status","request_id":"request-1","dir":"~/projects/demo","include_github":true,` +
		`"command":"touch ` + planted + `","argv":["touch","` + planted + `"],"git_args":["-c","core.pager=touch ` + planted + `"],"gh_args":["extension","install"]}`)
	result := server.nextResult()

	if !result.OK {
		t.Fatalf("result = %+v; want the status collected as for any request", result)
	}
	if _, err := os.Stat(planted); err == nil {
		t.Fatal("a command carried by the request was run")
	}
	if ran := strings.Join(linesOf(t, calls), "\n"); strings.Contains(ran, "extension") || strings.Count(ran, "\n") != 3 {
		t.Fatalf("gh ran\n%s\nwant only the four fixed calls", ran)
	}
}
