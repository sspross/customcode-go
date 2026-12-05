package servercli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/servercli"
)

const (
	stubProgram = `#!/bin/sh
echo "$*" >> "$STUB_CALLS"
case "$1" in
status)
	cat "$STUB_STATUS"
	;;
serve)
	echo "serving"
	if [ -n "$STUB_SERVE_WAITS_FOR_CONSENT" ]; then
		echo "To enable serve, visit: https://login.example/consent"
		exec sleep 3600
	fi
	if [ -n "$STUB_SERVE_FAILS" ]; then
		echo "serve is not enabled on this network" >&2
		exit 1
	fi
	;;
esac
`
	loggedInStatus  = `{"BackendState":"Running","Self":{"DNSName":"server.example.ts.net."}}`
	loggedOutStatus = `{"BackendState":"NeedsLogin","Self":{"DNSName":""}}`
)

type stubbedHost struct {
	dataDir   string
	callsFile string
}

func hostWithStubProgram(t *testing.T, status string) stubbedHost {
	t.Helper()
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	t.Setenv("CUSTOMCODE_PORT", "")
	t.Setenv("CUSTOMCODE_URL", "")
	directory := t.TempDir()
	programDirectory := filepath.Join(directory, "bin")
	if err := os.Mkdir(programDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(programDirectory, "tailscale"), []byte(stubProgram), 0o755); err != nil {
		t.Fatal(err)
	}
	statusFile := filepath.Join(directory, "status.json")
	if err := os.WriteFile(statusFile, []byte(status), 0o600); err != nil {
		t.Fatal(err)
	}
	host := stubbedHost{dataDir: filepath.Join(directory, "data"), callsFile: filepath.Join(directory, "calls")}
	t.Setenv("STUB_CALLS", host.callsFile)
	t.Setenv("STUB_STATUS", statusFile)
	t.Setenv("STUB_SERVE_FAILS", "")
	t.Setenv("STUB_SERVE_WAITS_FOR_CONSENT", "")
	t.Setenv("PATH", programDirectory+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	return host
}

func (h stubbedHost) calls(t *testing.T) []string {
	t.Helper()
	recorded, err := os.ReadFile(h.callsFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(recorded), "\n"), "\n")
}

func (h stubbedHost) urlTheNextCommandUses(t *testing.T) string {
	t.Helper()
	base, _ := printedSetupLink(t, "--data-dir", h.dataDir)
	return base
}

func runTailscaleCommand(t *testing.T, answer string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := servercli.Tailscale(context.Background(), args, strings.NewReader(answer), &stdout, &stderr, servercli.ProgramOnPath)
	return exitCode, stdout.String(), stderr.String()
}

func assertCalls(t *testing.T, host stubbedHost, want ...string) {
	t.Helper()
	got := host.calls(t)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls of the program = %q; want %q", got, want)
	}
}

func TestTailscaleRunsExactlyTheLineItPrintedAndSetsTheURLToTheNodesHTTPSName(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)

	exitCode, stdout, stderr := runTailscaleCommand(t, "y\n", "--data-dir", host.dataDir)

	if exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	wantStdout := "This runs:\n" +
		"  tailscale serve --bg http://127.0.0.1:8000\n" +
		"and sets the URL to https://server.example.ts.net\n" +
		"Continue? [y/N] " +
		"serving\n" +
		"URL set to https://server.example.ts.net; restart the server to use it\n"
	if stdout != wantStdout {
		t.Fatalf("stdout = %q; want %q", stdout, wantStdout)
	}
	assertCalls(t, host, "status --json", "serve --bg http://127.0.0.1:8000")
	if used := host.urlTheNextCommandUses(t); used != "https://server.example.ts.net" {
		t.Fatalf("URL the next command uses = %q; want https://server.example.ts.net", used)
	}
}

func TestTailscalePointsTheLineAtThePortSetting(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)

	exitCode, stdout, stderr := runTailscaleCommand(t, "yes\n", "--data-dir", host.dataDir, "--port", "9000")

	if exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	if !strings.Contains(stdout, "  tailscale serve --bg http://127.0.0.1:9000\n") {
		t.Fatalf("stdout = %q; want the line for port 9000", stdout)
	}
	assertCalls(t, host, "status --json", "serve --bg http://127.0.0.1:9000")
}

func TestTailscaleDeclinedChangesNothing(t *testing.T) {
	for name, answer := range map[string]string{"no": "n\n", "enter alone": "\n", "no answer at all": "", "anything else": "maybe\n"} {
		t.Run(name, func(t *testing.T) {
			host := hostWithStubProgram(t, loggedInStatus)

			exitCode, stdout, stderr := runTailscaleCommand(t, answer, "--data-dir", host.dataDir)

			if exitCode != 0 || stderr != "" {
				t.Fatalf("exit code = %d, stderr = %q; want 0 and nothing", exitCode, stderr)
			}
			if !strings.HasSuffix(stdout, "Continue? [y/N] Nothing changed.\n") {
				t.Fatalf("stdout = %q; want it to end with the question and Nothing changed.", stdout)
			}
			assertCalls(t, host, "status --json")
			if used := host.urlTheNextCommandUses(t); used != "http://localhost:8000" {
				t.Fatalf("URL the next command uses = %q; want the unset default http://localhost:8000", used)
			}
		})
	}
}

func TestTailscaleWithYesAsksNothingAndStillPrintsTheLineBeforeRunningIt(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)

	exitCode, stdout, stderr := runTailscaleCommand(t, "", "--data-dir", host.dataDir, "--yes")

	if exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	wantStdout := "This runs:\n" +
		"  tailscale serve --bg http://127.0.0.1:8000\n" +
		"and sets the URL to https://server.example.ts.net\n" +
		"serving\n" +
		"URL set to https://server.example.ts.net; restart the server to use it\n"
	if stdout != wantStdout {
		t.Fatalf("stdout = %q; want %q", stdout, wantStdout)
	}
	assertCalls(t, host, "status --json", "serve --bg http://127.0.0.1:8000")
}

func TestTailscaleMissingFromThePathIsAOneLineError(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)
	t.Setenv("PATH", t.TempDir())

	exitCode, stdout, stderr := runTailscaleCommand(t, "y\n", "--data-dir", host.dataDir)

	want := "customcode tailscale: tailscale was not found on PATH\n"
	if exitCode != 1 || stderr != want || stdout != "" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 1, nothing, %q", exitCode, stdout, stderr, want)
	}
}

func TestTailscaleLoggedOutIsAOneLineErrorAndRunsNothing(t *testing.T) {
	host := hostWithStubProgram(t, loggedOutStatus)

	exitCode, stdout, stderr := runTailscaleCommand(t, "y\n", "--data-dir", host.dataDir)

	want := "customcode tailscale: tailscale is not logged in (state NeedsLogin), run tailscale up first\n"
	if exitCode != 1 || stderr != want || stdout != "" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 1, nothing, %q", exitCode, stdout, stderr, want)
	}
	assertCalls(t, host, "status --json")
}

func TestTailscaleWhoseStatusFailsIsAOneLineErrorNamingItsFirstLine(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)
	daemonDown := func(_ context.Context, argv []string, _ io.Writer) ([]byte, error) {
		if strings.Join(argv, " ") != "tailscale status --json" {
			t.Errorf("ran %q; want only the status call", argv)
		}
		return nil, errors.New("exit status 1: failed to connect to the local daemon\nis it running?")
	}
	var stdout, stderr bytes.Buffer

	exitCode := servercli.Tailscale(context.Background(), []string{"--data-dir", host.dataDir}, strings.NewReader("y\n"), &stdout, &stderr, daemonDown)

	want := "customcode tailscale: tailscale status failed: exit status 1: failed to connect to the local daemon\n"
	if exitCode != 1 || stderr.String() != want || stdout.String() != "" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 1, nothing, %q", exitCode, stdout.String(), stderr.String(), want)
	}
}

func TestTailscaleLeavesTheURLAloneWhenTheLineFails(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)
	t.Setenv("STUB_SERVE_FAILS", "1")

	exitCode, _, stderr := runTailscaleCommand(t, "y\n", "--data-dir", host.dataDir)

	want := "customcode tailscale: tailscale serve failed: exit status 1: serve is not enabled on this network\n"
	if exitCode != 1 || stderr != want {
		t.Fatalf("exit code = %d, stderr = %q; want 1, %q", exitCode, stderr, want)
	}
	if used := host.urlTheNextCommandUses(t); used != "http://localhost:8000" {
		t.Fatalf("URL the next command uses = %q; want the unset default http://localhost:8000", used)
	}
}

func TestTailscaleNeedsADataDirectoryAndAUsablePort(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)

	exitCode, _, stderr := runTailscaleCommand(t, "y\n")
	want := "customcode tailscale: no data directory given: pass --data-dir or set CUSTOMCODE_DATA_DIR\n"
	if exitCode != 2 || stderr != want {
		t.Fatalf("no data directory: exit code = %d, stderr = %q; want 2, %q", exitCode, stderr, want)
	}

	exitCode, _, stderr = runTailscaleCommand(t, "y\n", "--data-dir", host.dataDir, "--port", "0")
	want = "customcode tailscale: port \"0\": want the port the server listens on, from 1 to 65535\n"
	if exitCode != 2 || stderr != want {
		t.Fatalf("port 0: exit code = %d, stderr = %q; want 2, %q", exitCode, stderr, want)
	}
	assertCalls(t, host)
}

func TestTailscaleIsListedAsAServerCommand(t *testing.T) {
	_, _, usage := runServer(t)

	if !strings.Contains(usage, "tailscale") {
		t.Fatalf("usage = %q; want it to list tailscale", usage)
	}
}

func TestProgramOnPathReportsAMissingProgramAsNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := servercli.ProgramOnPath(context.Background(), []string{"tailscale", "status", "--json"}, nil)

	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("error = %v; want exec.ErrNotFound", err)
	}
}

type outputWatchedFor struct {
	mu      sync.Mutex
	written bytes.Buffer
	text    string
	seen    chan struct{}
	once    sync.Once
}

func watchOutputFor(text string) *outputWatchedFor {
	return &outputWatchedFor{text: text, seen: make(chan struct{})}
}

func (w *outputWatchedFor) Write(output []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.written.Write(output)
	if strings.Contains(w.written.String(), w.text) {
		w.once.Do(func() { close(w.seen) })
	}
	return len(output), nil
}

func (w *outputWatchedFor) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.written.String()
}

func TestTailscaleShowsWhatTheLinePrintsWhileItStillRuns(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)
	t.Setenv("STUB_SERVE_WAITS_FOR_CONSENT", "1")
	stdout := watchOutputFor("To enable serve, visit: https://login.example/consent\n")
	ctx, stopTheCommand := context.WithCancel(context.Background())
	defer stopTheCommand()
	exited := make(chan int, 1)

	go func() {
		exited <- servercli.TailscaleWithin(ctx, []string{"--data-dir", host.dataDir, "--yes"}, strings.NewReader(""), stdout, io.Discard,
			servercli.ProgramOnPath, time.Hour)
	}()

	select {
	case <-stdout.seen:
	case exitCode := <-exited:
		t.Fatalf("the command exited %d before the link of the waiting program was shown; stdout = %q", exitCode, stdout.String())
	}
	stopTheCommand()
	if exitCode := <-exited; exitCode != 1 {
		t.Fatalf("exit code of the stopped command = %d; want 1", exitCode)
	}
}

func TestTailscaleStopsALineThatDoesNotFinishAndSaysWhatToDo(t *testing.T) {
	host := hostWithStubProgram(t, loggedInStatus)
	t.Setenv("STUB_SERVE_WAITS_FOR_CONSENT", "1")
	var stdout, stderr bytes.Buffer

	exitCode := servercli.TailscaleWithin(context.Background(), []string{"--data-dir", host.dataDir, "--yes"}, strings.NewReader(""),
		&stdout, &stderr, servercli.ProgramOnPath, time.Second)

	wantStderr := "customcode tailscale: tailscale serve did not finish within 1 seconds and was stopped; the URL was not set.\n" +
		"If it printed a link above, open it, allow what it asks for, and run this command again.\n"
	if exitCode != 1 || stderr.String() != wantStderr {
		t.Fatalf("exit code = %d, stderr = %q; want 1, %q", exitCode, stderr.String(), wantStderr)
	}
	if !strings.Contains(stdout.String(), "To enable serve, visit: https://login.example/consent\n") {
		t.Fatalf("stdout = %q; want the link the program printed", stdout.String())
	}
	if used := host.urlTheNextCommandUses(t); used != "http://localhost:8000" {
		t.Fatalf("URL the next command uses = %q; want the unset default http://localhost:8000", used)
	}
}
