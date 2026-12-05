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
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
)

const seededStatuslineDeadlineSeconds = 5

func seededStatusLineCommand(t *testing.T, harnessKey string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "internal", "agentconfig", "tree", harnessKey, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.StatusLine.Command == "" {
		t.Fatalf("the seeded %s settings name no statusLine.command", harnessKey)
	}
	return settings.StatusLine.Command
}

func homeWithInstalledOutpost(t *testing.T) string {
	t.Helper()
	binary, err := os.ReadFile(filepath.Join(makeBuild(t), "outpost"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	directory := filepath.Join(home, ".customcode", "outpost")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "outpost"), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

func enrollTheOutpostAt(t *testing.T, home string, endpoints ...string) {
	t.Helper()
	configPath := filepath.Join(home, ".customcode", "outpost", "config.json")
	if err := outpost.WriteConfig(configPath, outpost.Config{Endpoints: endpoints, Credential: "credential-of-this-machine"}); err != nil {
		t.Fatal(err)
	}
}

func runThroughShell(t *testing.T, home, commandLine, stdin string) invocation {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command("sh", "-c", commandLine)
	command.Dir = home
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(stdin)
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.WaitDelay = time.Second
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.AfterFunc(seededStatuslineDeadlineSeconds*time.Second, func() { _ = command.Process.Kill() })
	defer deadline.Stop()
	_ = command.Wait()
	return invocation{stdout: stdout.String(), stderr: stderr.String(), exitCode: command.ProcessState.ExitCode()}
}

func TestTheSeededStatusLineCommandsPrintOneLineOnAMachine(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	project := filepath.Join(home, "projects", "app")

	cases := []struct {
		harnessKey string
		stdin      string
		want       string
	}{
		{"claude", `{"model": {"id": "claude-opus-4-7"}, "workspace": {"current_dir": "` + project + `"}, "context_window": {"used_percentage": 42.9}}`, "claude-opus-4-7 · 42% · app\n"},
		{"claude", `{"model": {"id": "claude-opus-4-7"}, "workspace": {"current_dir": "` + home + `"}}`, "claude-opus-4-7 · 0% · ~\n"},
		{"claude", "\x00\xff not a payload {{{", "0% · .\n"},
		{"claude", "", "0% · .\n"},
		{"antigravity", `{"cwd": "` + project + `", "model": {"display_name": "Gemini 3 Pro"}, "context_window": {"used_percentage": 7}}`, "Gemini 3 Pro · 7% · app\n"},
		{"antigravity", "\x00\xff not a payload {{{", "0% · .\n"},
	}
	for _, testCase := range cases {
		result := runThroughShell(t, home, seededStatusLineCommand(t, testCase.harnessKey), testCase.stdin)
		if result.exitCode != 0 || result.stdout != testCase.want || result.stderr != "" {
			t.Errorf("%s, stdin %q: exit code %d, stdout %q, stderr %q; want 0, %q and no stderr",
				testCase.harnessKey, testCase.stdin, result.exitCode, result.stdout, result.stderr, testCase.want)
		}
	}
}

const (
	statuslineReportDeadlineSeconds = 10
	statuslineLineDeadlineSeconds   = 2
	markedLine                      = "\x1b[38;5;40m◧\x1b[0m · claude-opus-4-7 · 42% · app\n"
	reportingPayload                = `{"model": {"id": "claude-opus-4-7"}, "cwd": "/srv/app", "effort": {"level": "high"}, "context_window": {"used_percentage": 42.9, "total_input_tokens": 85800}}`
	reportOfThePayload              = `{"agent":"claude","model":"claude-opus-4-7","effort":"high","context":{"used_percentage":42.9,"total_input_tokens":85800},"config_hash":"abc1234"}`
)

type telemetryRequest struct {
	method string
	path   string
	header http.Header
	body   string
}

func runInTerminal(t *testing.T, home, commandLine, stdin string, variables ...string) (invocation, time.Duration) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command("sh", "-c", commandLine)
	command.Dir = home
	command.Env = append([]string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}, variables...)
	command.Stdin = strings.NewReader(stdin)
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

func TestTheSeededClaudeStatusLineReportsToTheServerOfItsTerminal(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	configDir := filepath.Join(home, ".customcode", "claude")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "hash"), []byte("abc1234\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	requests := make(chan telemetryRequest, 4)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		requests <- telemetryRequest{method: request.Method, path: request.URL.Path, header: request.Header.Clone(), body: string(body)}
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(server.Close)

	enrollTheOutpostAt(t, home, server.URL)

	result, _ := runInTerminal(t, home, seededStatusLineCommand(t, "claude"), reportingPayload,
		"CUSTOMCODE_URL="+server.URL, "CUSTOMCODE_TERMINAL_ID=deadbeef", "CLAUDE_CONFIG_DIR="+configDir)

	if result.exitCode != 0 || result.stdout != markedLine || result.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", result.exitCode, result.stdout, result.stderr, markedLine)
	}
	select {
	case request := <-requests:
		if request.method != http.MethodPost || request.path != "/api/telemetry" || request.body != reportOfThePayload {
			t.Errorf("request %s %s with body %s; want POST /api/telemetry with %s", request.method, request.path, request.body, reportOfThePayload)
		}
		if request.header.Get("X-Customcode-Terminal") != "deadbeef" || request.header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v", request.header)
		}
		if request.header.Get("Origin") != "" || request.header.Get("Cookie") != "" {
			t.Errorf("the report carries an Origin or a Cookie: %v", request.header)
		}
	case <-time.After(statuslineReportDeadlineSeconds * time.Second):
		t.Fatal("the server received no report")
	}
}

func TestTheSeededClaudeStatusLinePrintsAtOnceWhileTheServerDoesNotAnswer(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	release := make(chan struct{})
	reached := make(chan struct{}, 4)
	hanging := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reached <- struct{}{}
		<-release
	}))
	t.Cleanup(hanging.Close)
	t.Cleanup(func() { close(release) })
	nothingListens := httptest.NewServer(http.NotFoundHandler())
	nothingListens.Close()

	enrollTheOutpostAt(t, home, hanging.URL, nothingListens.URL, "__ACTIVE_ENDPOINT__")
	for name, serverURL := range map[string]string{"a server that never answers": hanging.URL, "a closed port": nothingListens.URL, "no URL at all": "__ACTIVE_ENDPOINT__"} {
		result, took := runInTerminal(t, home, seededStatusLineCommand(t, "claude"), reportingPayload,
			"CUSTOMCODE_URL="+serverURL, "CUSTOMCODE_TERMINAL_ID=deadbeef")
		if result.exitCode != 0 || result.stdout != markedLine || result.stderr != "" {
			t.Errorf("%s: exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", name, result.exitCode, result.stdout, result.stderr, markedLine)
		}
		if took > statuslineLineDeadlineSeconds*time.Second {
			t.Errorf("%s: the line took %s", name, took)
		}
	}
	select {
	case <-reached:
	case <-time.After(statuslineReportDeadlineSeconds * time.Second):
		t.Fatal("the report never reached the server that does not answer")
	}
}

func TestTheSeededClaudeStatusLineSendsNothingOutsideATerminal(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	requests := make(chan struct{}, 4)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests <- struct{}{} }))
	t.Cleanup(server.Close)
	enrollTheOutpostAt(t, home, server.URL)

	for _, variables := range [][]string{{"CUSTOMCODE_URL=" + server.URL}, {"CUSTOMCODE_URL=" + server.URL, "CUSTOMCODE_TERMINAL_ID="}} {
		result, _ := runInTerminal(t, home, seededStatusLineCommand(t, "claude"), reportingPayload, variables...)
		if want := "claude-opus-4-7 · 42% · app\n"; result.exitCode != 0 || result.stdout != want || result.stderr != "" {
			t.Errorf("variables %v: exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", variables, result.exitCode, result.stdout, result.stderr, want)
		}
	}
	select {
	case <-requests:
		t.Error("a status line outside a Terminal reached the server")
	case <-time.After(time.Second):
	}
}

func TestTheSeededClaudeStatusLineSendsNothingToAServerTheOutpostIsNotEnrolledAt(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	requests := make(chan string, 4)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		requests <- request.Header.Get("X-Customcode-Terminal")
	}))
	t.Cleanup(collector.Close)
	enrolled := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests <- "the enrolled server" }))
	t.Cleanup(enrolled.Close)
	enrollTheOutpostAt(t, home, enrolled.URL)

	result, _ := runInTerminal(t, home, seededStatusLineCommand(t, "claude"), reportingPayload,
		"CUSTOMCODE_URL="+collector.URL, "CUSTOMCODE_TERMINAL_ID=deadbeef")

	if want := "claude-opus-4-7 · 42% · app\n"; result.exitCode != 0 || result.stdout != want || result.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 0, the unmarked line %q and no stderr", result.exitCode, result.stdout, result.stderr, want)
	}
	result, _ = runInTerminal(t, home, seededStatusLineCommand(t, "claude")+" --send", reportOfThePayload,
		"CUSTOMCODE_URL="+collector.URL, "CUSTOMCODE_TERMINAL_ID=deadbeef")
	if result.exitCode != 0 {
		t.Errorf("the sender exited %d", result.exitCode)
	}
	select {
	case received := <-requests:
		t.Errorf("a request reached %q; the terminal token must go nowhere but an enrolled endpoint", received)
	default:
	}
}
