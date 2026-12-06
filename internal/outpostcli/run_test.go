package outpostcli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/wire"
)

const testWaitSeconds = 5

func writeConfig(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CUSTOMCODE_OUTPOST_CONFIG", path)
}

type logAProbeMayStillWriteAfterTheRunEnded struct {
	lock    sync.Mutex
	content bytes.Buffer
}

func (log *logAProbeMayStillWriteAfterTheRunEnded) Write(chunk []byte) (int, error) {
	log.lock.Lock()
	defer log.lock.Unlock()
	return log.content.Write(chunk)
}

func (log *logAProbeMayStillWriteAfterTheRunEnded) String() string {
	log.lock.Lock()
	defer log.lock.Unlock()
	return log.content.String()
}

func runOutpost(args ...string) (exitCode int, stderr string) {
	var stdout bytes.Buffer
	errors := &logAProbeMayStillWriteAfterTheRunEnded{}
	exitCode = cli.Run("outpost", outpostcli.Commands(), args, &stdout, errors)
	return exitCode, errors.String()
}

func TestRunFailsWithoutEndpoints(t *testing.T) {
	writeConfig(t, `{"endpoints":[],"credential":"secret-credential"}`)

	exitCode, stderr := runOutpost("run")
	if exitCode != 1 {
		t.Fatalf("exit code %d, want 1", exitCode)
	}
	if !strings.Contains(stderr, "no endpoints configured") {
		t.Fatalf("stderr %q does not name the reason", stderr)
	}
}

func TestRunFailsWithoutAConfigFile(t *testing.T) {
	t.Setenv("CUSTOMCODE_OUTPOST_CONFIG", filepath.Join(t.TempDir(), "absent.json"))

	exitCode, stderr := runOutpost("run")
	if exitCode != 1 || !strings.Contains(stderr, "absent.json") {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
}

func TestRunSaysHelloWithTheConfiguredCredentialAndStopsOnSIGTERM(t *testing.T) {
	hellos := make(chan wire.Hello, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		_, frame, err := conn.Read(request.Context())
		if err != nil {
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
		reply, _ := wire.Encode(wire.HelloOK{MachineID: 1, Name: "vm", ServerVersion: "1.2.3"})
		_ = conn.Write(request.Context(), websocket.MessageText, reply)
		hellos <- hello
		for {
			if _, _, err := conn.Read(request.Context()); err != nil {
				return
			}
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	writeConfig(t, `{"endpoints":["`+server.URL+`"],"credential":"secret-credential"}`)

	exitCodes := make(chan int, 1)
	go func() {
		exitCode, _ := runOutpost("run")
		exitCodes <- exitCode
	}()

	select {
	case hello := <-hellos:
		if hello.Credential != "secret-credential" || len(hello.Terminals) != 0 {
			t.Errorf("got hello %+v", hello)
		}
	case <-time.After(testWaitSeconds * time.Second):
		t.Fatal("timed out waiting for the hello")
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case exitCode := <-exitCodes:
		if exitCode != 0 {
			t.Fatalf("exit code %d, want 0", exitCode)
		}
	case <-time.After(testWaitSeconds * time.Second):
		t.Fatal("timed out waiting for run to stop")
	}
}

func TestRunSpawnsAShellWhenTheServerAsksForATerminal(t *testing.T) {
	results := make(chan wire.Message, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		if _, _, err := conn.Read(request.Context()); err != nil {
			return
		}
		helloOK, _ := wire.Encode(wire.HelloOK{MachineID: 1, Name: "vm", ServerVersion: "1.2.3"})
		_ = conn.Write(request.Context(), websocket.MessageText, helloOK)
		spawn, _ := wire.Encode(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Cols: 80, Rows: 24})
		_ = conn.Write(request.Context(), websocket.MessageText, spawn)
		for {
			messageType, frame, err := conn.Read(request.Context())
			if err != nil {
				return
			}
			if messageType != websocket.MessageText {
				continue
			}
			message, err := wire.Decode(frame)
			if err != nil {
				t.Errorf("decode %s: %v", frame, err)
				return
			}
			if _, isSpawnResult := message.(wire.SpawnResult); !isSpawnResult {
				continue
			}
			select {
			case results <- message:
			default:
			}
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	writeConfig(t, `{"endpoints":["`+server.URL+`"],"credential":"secret-credential"}`)
	t.Setenv("SHELL", "/bin/sh")

	exitCodes := make(chan int, 1)
	go func() {
		exitCode, _ := runOutpost("run")
		exitCodes <- exitCode
	}()

	select {
	case got := <-results:
		if want := (wire.SpawnResult{TerminalID: 7, OK: true}); got != want {
			t.Errorf("got %#v, want %#v", got, want)
		}
	case <-time.After(testWaitSeconds * time.Second):
		t.Error("timed out waiting for the spawn_result")
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exitCodes:
	case <-time.After(testWaitSeconds * time.Second):
		t.Fatal("timed out waiting for run to stop")
	}
}
