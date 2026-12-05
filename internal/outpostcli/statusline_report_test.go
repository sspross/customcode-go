package outpostcli_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/statusline"
)

const (
	markedClaudeCodeLine = "\x1b[38;5;40m◧\x1b[0m · claude-opus-4-7 · 42% · web\n"
	claudeCodeReport     = `{"agent":"claude","model":"claude-opus-4-7","effort":"high",` +
		`"context":{"used_percentage":42.9,"total_input_tokens":85800},` +
		`"rate_limits":{"five_hour":{"used_percentage":12,"resets_at":"2026-12-04T16:00:00Z"}}}`
)

func terminalVariables() map[string]string {
	return map[string]string{"CUSTOMCODE_URL": "https://customcode.example.com", "CUSTOMCODE_TERMINAL_ID": "deadbeef"}
}

func TestStatuslineInATerminalStartsTheSenderWithTheClaudeReportAndMarksTheLine(t *testing.T) {
	machine := &statuslineMachine{stdin: strings.NewReader(claudeCodePayload), variables: terminalVariables()}

	expectLine(t, machine.run("--harness", "claude"), markedClaudeCodeLine)

	if len(machine.started) != 1 || machine.started[0].harnessKey != "claude" || machine.started[0].report != claudeCodeReport {
		t.Errorf("started senders %+v, want one for claude with %s", machine.started, claudeCodeReport)
	}
}

func TestStatuslineOutsideATerminalSendsNothingAndDrawsNoMark(t *testing.T) {
	for name, variables := range map[string]map[string]string{
		"neither variable":  nil,
		"only the URL":      {"CUSTOMCODE_URL": "https://customcode.example.com"},
		"only the token":    {"CUSTOMCODE_TERMINAL_ID": "deadbeef"},
		"an empty token":    {"CUSTOMCODE_URL": "https://customcode.example.com", "CUSTOMCODE_TERMINAL_ID": ""},
		"only a Config Dir": {"CLAUDE_CONFIG_DIR": "/home/dev/.customcode/claude"},
	} {
		t.Run(name, func(t *testing.T) {
			machine := &statuslineMachine{stdin: strings.NewReader(claudeCodePayload), variables: variables}
			expectLine(t, machine.run("--harness", "claude"), "claude-opus-4-7 · 42% · web\n")
			if len(machine.started) != 0 {
				t.Errorf("started senders %+v, want none", machine.started)
			}
		})
	}
}

func TestStatuslinePrintsItsLineWhenTheSenderCannotStart(t *testing.T) {
	machine := &statuslineMachine{stdin: strings.NewReader(claudeCodePayload), variables: terminalVariables(), senderFailure: errors.New("fork: resource temporarily unavailable")}
	expectLine(t, machine.run("--harness", "claude"), markedClaudeCodeLine)
}

func TestStatuslineReportsAHeartbeatFromInputThatIsNotAPayload(t *testing.T) {
	machine := &statuslineMachine{stdin: failingReader{}, variables: terminalVariables()}

	expectLine(t, machine.run("--harness", "claude"), "\x1b[38;5;40m◧\x1b[0m · 0% · .\n")

	if len(machine.started) != 1 || machine.started[0].report != `{"agent":"claude"}` {
		t.Errorf("started senders %+v", machine.started)
	}
}

func TestStatuslineReportsTheModelScopedWeeklyLimitsOfClaudeCode(t *testing.T) {
	nine := 9.0
	machine := &statuslineMachine{
		stdin:     strings.NewReader(`{}`),
		variables: terminalVariables(),
		weeklyScoped: func() []statusline.ScopedWindow {
			return []statusline.ScopedWindow{{Label: "Fable", UsedPercentage: &nine}}
		},
	}

	machine.run("--harness", "claude")

	if want := `{"agent":"claude","rate_limits":{"weekly_scoped":[{"label":"Fable","used_percentage":9}]}}`; len(machine.started) != 1 || machine.started[0].report != want {
		t.Errorf("started senders %+v, want one with %s", machine.started, want)
	}
}

func TestStatuslineSendsNoReportTooLargeToHandToTheSender(t *testing.T) {
	machine := &statuslineMachine{
		stdin:     strings.NewReader(claudeCodePayload),
		variables: terminalVariables(),
		weeklyScoped: func() []statusline.ScopedWindow {
			return []statusline.ScopedWindow{{Label: strings.Repeat("l", 20000)}}
		},
	}
	expectLine(t, machine.run("--harness", "claude"), "claude-opus-4-7 · 42% · web\n")
	if len(machine.started) != 0 {
		t.Errorf("started senders %+v, want none", machine.started)
	}
}

func TestStatuslineSendPostsTheReportOnStdinToTheServerOfTheTerminalAndPrintsNothing(t *testing.T) {
	type received struct{ path, token, body string }
	requests := make(chan received, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		requests <- received{path: request.URL.Path, token: request.Header.Get("X-Customcode-Terminal"), body: string(body)}
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(server.Close)
	machine := &statuslineMachine{
		stdin:      strings.NewReader(claudeCodeReport),
		variables:  map[string]string{"CUSTOMCODE_URL": server.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"},
		enrolledAt: []string{server.URL},
	}

	got := machine.run("--harness", "claude", "--send")

	if got.exitCode != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want a silent 0", got.exitCode, got.stdout, got.stderr)
	}
	if len(machine.started) != 0 {
		t.Errorf("the sender started %d senders of its own", len(machine.started))
	}
	select {
	case request := <-requests:
		if want := (received{path: "/api/telemetry", token: "deadbeef", body: claudeCodeReport}); request != want {
			t.Errorf("request %+v, want %+v", request, want)
		}
	default:
		t.Error("the server received no report")
	}
}

func TestStatuslineSendStaysSilentWhateverFails(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	machines := map[string]*statuslineMachine{
		"no variables":       {stdin: strings.NewReader(claudeCodeReport)},
		"nothing listens":    {stdin: strings.NewReader(claudeCodeReport), variables: map[string]string{"CUSTOMCODE_URL": closed.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}, enrolledAt: []string{closed.URL}},
		"a URL of no server": {stdin: strings.NewReader(claudeCodeReport), variables: map[string]string{"CUSTOMCODE_URL": "__ACTIVE_ENDPOINT__", "CUSTOMCODE_TERMINAL_ID": "deadbeef"}, enrolledAt: []string{"__ACTIVE_ENDPOINT__"}},
		"unreadable stdin":   {stdin: failingReader{}, variables: map[string]string{"CUSTOMCODE_URL": closed.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}, enrolledAt: []string{closed.URL}},
	}
	for name, machine := range machines {
		t.Run(name, func(t *testing.T) {
			if got := machine.run("--harness", "claude", "--send"); got.exitCode != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("exit code %d, stdout %q, stderr %q; want a silent 0", got.exitCode, got.stdout, got.stderr)
			}
		})
	}
}

func TestStatuslineSendsNothingToAURLTheOutpostIsNotEnrolledAt(t *testing.T) {
	requests := make(chan string, 2)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		requests <- request.Header.Get("X-Customcode-Terminal")
	}))
	t.Cleanup(collector.Close)
	variables := map[string]string{"CUSTOMCODE_URL": collector.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}

	drawing := &statuslineMachine{stdin: strings.NewReader(claudeCodePayload), variables: variables}
	expectLine(t, drawing.run("--harness", "claude"), "claude-opus-4-7 · 42% · web\n")
	if len(drawing.started) != 0 {
		t.Errorf("started senders %+v, want none", drawing.started)
	}

	sending := &statuslineMachine{stdin: strings.NewReader(claudeCodeReport), variables: variables}
	if got := sending.run("--harness", "claude", "--send"); got.exitCode != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want a silent 0", got.exitCode, got.stdout, got.stderr)
	}
	select {
	case token := <-requests:
		t.Errorf("the terminal token %q went to a server the Outpost is not enrolled at", token)
	default:
	}
}

func TestStatuslineReadsTheEnrolledEndpointsFromTheOutpostsConfigOnThisMachine(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		requests <- request.Header.Get("X-Customcode-Terminal")
	}))
	t.Cleanup(server.Close)
	home := t.TempDir()
	configPath := filepath.Join(home, ".customcode", "outpost", "config.json")
	if err := outpost.WriteConfig(configPath, outpost.Config{Endpoints: []string{"https://customcode.example.com", server.URL}, Credential: "secret"}); err != nil {
		t.Fatal(err)
	}
	send := func(serverURL string) {
		variables := map[string]string{"CUSTOMCODE_URL": serverURL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}
		command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{
			Stdin:         strings.NewReader(claudeCodeReport),
			HomeDirectory: func() (string, error) { return home, nil },
			Getenv:        func(name string) string { return variables[name] },
		})
		if exitCode := command.Run([]string{"--harness", "claude", "--send"}, io.Discard, io.Discard); exitCode != 0 {
			t.Fatalf("exit code %d, want 0", exitCode)
		}
	}
	notEnrolled := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		requests <- "to the server of no endpoint: " + request.Header.Get("X-Customcode-Terminal")
	}))
	t.Cleanup(notEnrolled.Close)

	send(notEnrolled.URL)
	send(server.URL)

	if got := <-requests; got != "deadbeef" {
		t.Errorf("first request received: %q; want only the one to the enrolled endpoint", got)
	}
}
