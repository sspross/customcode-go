package outpostcli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func runOutpost(args ...string) (exitCode int, stderr string) {
	var stdout, errors bytes.Buffer
	exitCode = cli.Run("outpost", outpostcli.Commands(), args, &stdout, &errors)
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
