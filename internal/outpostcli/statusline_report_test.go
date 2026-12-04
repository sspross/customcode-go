package outpostcli_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
		stdin:     strings.NewReader(claudeCodeReport),
		variables: map[string]string{"CUSTOMCODE_URL": server.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"},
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
		"nothing listens":    {stdin: strings.NewReader(claudeCodeReport), variables: map[string]string{"CUSTOMCODE_URL": closed.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}},
		"a URL of no server": {stdin: strings.NewReader(claudeCodeReport), variables: map[string]string{"CUSTOMCODE_URL": "__ACTIVE_ENDPOINT__", "CUSTOMCODE_TERMINAL_ID": "deadbeef"}},
		"unreadable stdin":   {stdin: failingReader{}, variables: map[string]string{"CUSTOMCODE_URL": closed.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"}},
	}
	for name, machine := range machines {
		t.Run(name, func(t *testing.T) {
			if got := machine.run("--harness", "claude", "--send"); got.exitCode != 0 || got.stdout != "" || got.stderr != "" {
				t.Errorf("exit code %d, stdout %q, stderr %q; want a silent 0", got.exitCode, got.stdout, got.stderr)
			}
		})
	}
}
