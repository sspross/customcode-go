package repocheck_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	reportArrivalDeadlineSeconds = 10
	promptRenderDeadlineSeconds  = 2
	markedLineOfTheAgyPayload    = "\x1b[38;5;40m◧\x1b[0m · Gemini 4 Argon · 1% · app\n"
	agyPayloadOnAMachine         = `{
  "cwd": "/srv/app",
  "account": {"email": "someone@customcode.example.com"},
  "model": {"display_name": "Gemini 4 Argon", "effort": "medium"},
  "context_window": {"total_input_tokens": 13732, "context_window_size": 1048576, "used_percentage": 1.31},
  "quota": {"gemini-5h": {"remaining_fraction": 0.25, "reset_time": "2026-11-18T12:34:53Z"}}
}`
)

type arrivedReport struct {
	path    string
	headers http.Header
	body    []byte
}

func runAgyStatusLineInATerminal(t *testing.T, home, serverURL string) (invocation, time.Duration) {
	t.Helper()
	enrollTheOutpostAt(t, home, serverURL)
	var stdout, stderr bytes.Buffer
	command := exec.Command("sh", "-c", seededStatusLineCommand(t, "antigravity"))
	command.Dir = home
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "CUSTOMCODE_URL=" + serverURL, "CUSTOMCODE_TERMINAL_ID=token-of-this-terminal"}
	command.Stdin = strings.NewReader(agyPayloadOnAMachine)
	command.Stdout = &stdout
	command.Stderr = &stderr
	started := time.Now()
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.AfterFunc(seededStatuslineDeadlineSeconds*time.Second, func() { _ = command.Process.Kill() })
	defer deadline.Stop()
	_ = command.Wait()
	return invocation{stdout: stdout.String(), stderr: stderr.String(), exitCode: command.ProcessState.ExitCode()}, time.Since(started)
}

func TestTheSeededAntigravityStatusLineReportsToTheTerminalsOwnServer(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	applied := filepath.Join(home, ".customcode", "antigravity")
	if err := os.MkdirAll(applied, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(applied, "hash"), []byte("abc1234\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	arrived := make(chan arrivedReport, 4)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		arrived <- arrivedReport{path: request.Method + " " + request.URL.Path, headers: request.Header.Clone(), body: body}
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(server.Close)

	result, _ := runAgyStatusLineInATerminal(t, home, server.URL)

	if result.exitCode != 0 || result.stdout != markedLineOfTheAgyPayload || result.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", result.exitCode, result.stdout, result.stderr, markedLineOfTheAgyPayload)
	}
	var report arrivedReport
	select {
	case report = <-arrived:
	case <-time.After(reportArrivalDeadlineSeconds * time.Second):
		t.Fatalf("no report reached the server within %d seconds", reportArrivalDeadlineSeconds)
	}
	if report.path != "POST /api/telemetry" || report.headers.Get("X-Customcode-Terminal") != "token-of-this-terminal" || report.headers.Get("Origin") != "" {
		t.Errorf("the request is %s with headers %v", report.path, report.headers)
	}
	var got, want map[string]any
	if err := json.Unmarshal(report.body, &got); err != nil {
		t.Fatalf("the body %q: %v", report.body, err)
	}
	_ = json.Unmarshal([]byte(`{
		"agent": "antigravity", "model": "Gemini 4 Argon", "effort": "medium",
		"context": {"used_percentage": 1.31, "total_input_tokens": 13732, "window_tokens": 1048576},
		"rate_limits": {"five_hour": {"used_percentage": 75, "resets_at": "2026-11-18T12:34:53Z"}},
		"config_hash": "abc1234"
	}`), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the body is\n%s\nwant\n%v", report.body, want)
	}
	if strings.Contains(string(report.body), "customcode.example.com") {
		t.Errorf("the account email left the Machine: %s", report.body)
	}
}

func TestTheSeededAntigravityStatusLinePrintsAtOnceWhenTheServerCannotBeReached(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	testEnded := make(chan struct{})
	neverAnswering := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		select {
		case <-request.Context().Done():
		case <-testEnded:
		}
	}))
	t.Cleanup(neverAnswering.Close)
	t.Cleanup(func() { close(testEnded) })
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	for name, serverURL := range map[string]string{"a server that never answers": neverAnswering.URL, "a closed port": closed.URL, "no URL at all": "__ACTIVE_ENDPOINT__"} {
		result, took := runAgyStatusLineInATerminal(t, home, serverURL)

		if result.exitCode != 0 || result.stdout != markedLineOfTheAgyPayload || result.stderr != "" {
			t.Errorf("%s: exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", name, result.exitCode, result.stdout, result.stderr, markedLineOfTheAgyPayload)
		}
		if took > promptRenderDeadlineSeconds*time.Second {
			t.Errorf("%s: the status line took %s; the Harness waits for it on every render", name, took)
		}
	}
}
