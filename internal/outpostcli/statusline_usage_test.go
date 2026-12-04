package outpostcli_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
	"github.com/sspross/customcode-go/internal/outpostcli"
)

const (
	plantedAccessToken = "tok-only-the-usage-endpoint-may-see"
	usageOfFable       = `{"limits": [{"kind": "weekly_scoped", "percent": 9, "resets_at": "2026-12-10T15:00:00+00:00", "scope": {"model": {"display_name": "Fable"}}}]}`
	reportWithFable    = `{"agent":"claude","rate_limits":{"weekly_scoped":[{"label":"Fable","used_percentage":9,"resets_at":"2026-12-10T15:00:00Z"}]}}`
	reportWithoutFable = `{"agent":"claude"}`
	markedEmptyLine    = "\x1b[38;5;40m◧\x1b[0m · 0% · .\n"
)

var usageClock = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

type usageTerminal struct {
	home             string
	variables        map[string]string
	now              time.Time
	refreshFailure   error
	usageStatus      int
	usageAnswer      string
	withoutClient    bool
	startedSenders   []string
	startedRefreshes int
	usageRequests    []*http.Request
}

func terminalOnAMachine(t *testing.T) *usageTerminal {
	t.Helper()
	home := t.TempDir()
	for _, directory := range []string{"claude", "outpost"} {
		if err := os.MkdirAll(filepath.Join(home, ".customcode", directory), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return &usageTerminal{
		home: home,
		now:  usageClock,
		variables: map[string]string{
			"CUSTOMCODE_URL":         "https://customcode.example.com",
			"CUSTOMCODE_TERMINAL_ID": "deadbeef",
			"CLAUDE_CONFIG_DIR":      "~/.customcode/claude",
		},
		usageAnswer: usageOfFable,
	}
}

func terminalOnAMachineWithALogin(t *testing.T) *usageTerminal {
	t.Helper()
	terminal := terminalOnAMachine(t)
	credentials := `{"claudeAiOauth": {"accessToken": "` + plantedAccessToken + `"}}`
	if err := os.WriteFile(filepath.Join(terminal.home, ".customcode", "claude", ".credentials.json"), []byte(credentials), 0o600); err != nil {
		t.Fatal(err)
	}
	return terminal
}

func (terminal *usageTerminal) usageClient(t *testing.T) func() (*http.Client, error) {
	t.Helper()
	if terminal.withoutClient {
		return func() (*http.Client, error) { return nil, errors.New("no gate") }
	}
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		t.Fatal(err)
	}
	client := outboundtest.Client(gate, outboundtest.Hosts{"api.anthropic.com": http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		terminal.usageRequests = append(terminal.usageRequests, request)
		if terminal.usageStatus != 0 {
			writer.WriteHeader(terminal.usageStatus)
		}
		_, _ = io.WriteString(writer, terminal.usageAnswer)
	})})
	return func() (*http.Client, error) { return client, nil }
}

func (terminal *usageTerminal) run(t *testing.T, args ...string) statuslineRun {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{
		Stdin:         strings.NewReader(`{}`),
		HomeDirectory: func() (string, error) { return terminal.home, nil },
		Getenv:        func(name string) string { return terminal.variables[name] },
		Now:           func() time.Time { return terminal.now },
		StartSender: func(_ string, report []byte) error {
			terminal.startedSenders = append(terminal.startedSenders, string(report))
			return nil
		},
		StartClaudeUsageRefresh: func() error {
			terminal.startedRefreshes++
			return terminal.refreshFailure
		},
		ClaudeUsageClient: terminal.usageClient(t),
		EnrolledEndpoints: func() []string { return []string{terminal.variables["CUSTOMCODE_URL"]} },
	})
	exitCode := command.Run(args, &stdout, &stderr)
	return statuslineRun{stdout: stdout.String(), stderr: stderr.String(), exitCode: exitCode}
}

func (terminal *usageTerminal) expectSilentRefresh(t *testing.T, harnessKey string) {
	t.Helper()
	if got := terminal.run(t, "--harness", harnessKey, "--refresh-usage"); got.exitCode != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want a silent 0", got.exitCode, got.stdout, got.stderr)
	}
}

func (terminal *usageTerminal) lastReport(t *testing.T) string {
	t.Helper()
	if len(terminal.startedSenders) == 0 {
		t.Fatal("no sender was started")
	}
	return terminal.startedSenders[len(terminal.startedSenders)-1]
}

func TestStatuslineOnAMachineWithAClaudeLoginStartsOneUsageRefreshPerFiveMinutes(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)

	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)
	terminal.now = usageClock.Add(299 * time.Second)
	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)

	if terminal.startedRefreshes != 1 {
		t.Errorf("%d usage refreshes started within five minutes, want one", terminal.startedRefreshes)
	}
	terminal.now = usageClock.Add(300 * time.Second)
	terminal.run(t, "--harness", "claude")
	if terminal.startedRefreshes != 2 {
		t.Errorf("%d usage refreshes started after five minutes, want two", terminal.startedRefreshes)
	}
	if len(terminal.usageRequests) != 0 {
		t.Errorf("the status line itself asked the usage endpoint %d times", len(terminal.usageRequests))
	}
}

func TestAUsageRefreshThatFailsToStartIsNotTriedAgainWithinFiveMinutes(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)
	terminal.refreshFailure = errors.New("fork: resource temporarily unavailable")

	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)
	terminal.now = usageClock.Add(time.Minute)
	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)

	if terminal.startedRefreshes != 1 {
		t.Errorf("%d usage refreshes started, want one", terminal.startedRefreshes)
	}
}

func TestStatuslineStartsNoUsageRefreshWithoutALoginFile(t *testing.T) {
	terminal := terminalOnAMachine(t)

	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)

	if terminal.startedRefreshes != 0 {
		t.Errorf("%d usage refreshes started without a login file", terminal.startedRefreshes)
	}
	terminal.expectSilentRefresh(t, "claude")
	if len(terminal.usageRequests) != 0 {
		t.Errorf("%d requests to the usage endpoint without a login file", len(terminal.usageRequests))
	}
}

func TestStatuslineOutsideATerminalStartsNoUsageRefresh(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)
	delete(terminal.variables, "CUSTOMCODE_TERMINAL_ID")

	expectLine(t, terminal.run(t, "--harness", "claude"), "0% · .\n")

	if terminal.startedRefreshes != 0 {
		t.Errorf("%d usage refreshes started outside a Terminal", terminal.startedRefreshes)
	}
}

func TestTheAntigravityStatuslineStartsNoUsageRefresh(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)

	terminal.run(t, "--harness", "antigravity")
	terminal.expectSilentRefresh(t, "antigravity")

	if terminal.startedRefreshes != 0 || len(terminal.usageRequests) != 0 {
		t.Errorf("%d refreshes started and %d requests sent for Antigravity", terminal.startedRefreshes, len(terminal.usageRequests))
	}
}

func TestTheUsageRefreshAsksAnthropicAndTheNextStatuslineReportsTheLimit(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)

	terminal.expectSilentRefresh(t, "claude")

	if len(terminal.usageRequests) != 1 {
		t.Fatalf("%d requests to the usage endpoint, want one", len(terminal.usageRequests))
	}
	if request := terminal.usageRequests[0]; request.URL.String() != "https://api.anthropic.com/api/oauth/usage" || request.Header.Get("Authorization") != "Bearer "+plantedAccessToken {
		t.Errorf("request to %s with authorization %q", request.URL, request.Header.Get("Authorization"))
	}
	if len(terminal.startedSenders) != 0 || terminal.startedRefreshes != 0 {
		t.Errorf("the refresh started %d senders and %d refreshes of its own", len(terminal.startedSenders), terminal.startedRefreshes)
	}
	terminal.now = usageClock.Add(10 * time.Second)
	expectLine(t, terminal.run(t, "--harness", "claude"), markedEmptyLine)
	if got := terminal.lastReport(t); got != reportWithFable {
		t.Errorf("report %s, want %s", got, reportWithFable)
	}
}

func TestACachedLimitOlderThanHalfAnHourIsNotReported(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)
	terminal.expectSilentRefresh(t, "claude")

	terminal.now = usageClock.Add(1800 * time.Second)
	terminal.run(t, "--harness", "claude")
	if got := terminal.lastReport(t); got != reportWithFable {
		t.Errorf("report after half an hour %s, want %s", got, reportWithFable)
	}
	terminal.now = usageClock.Add(1801 * time.Second)
	terminal.run(t, "--harness", "claude")
	if got := terminal.lastReport(t); got != reportWithoutFable {
		t.Errorf("report after more than half an hour %s, want %s", got, reportWithoutFable)
	}
}

func TestNothingOfTheLoginReachesTheServerOfTheTerminal(t *testing.T) {
	terminal := terminalOnAMachineWithALogin(t)
	terminal.usageAnswer = `{"limits": [{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": "Fable"}}}], "account": {"email": "dev@customcode.example.com"}, "organization": "acme"}`

	terminal.expectSilentRefresh(t, "claude")
	got := terminal.run(t, "--harness", "claude")

	want := `{"agent":"claude","rate_limits":{"weekly_scoped":[{"label":"Fable","used_percentage":9}]}}`
	if report := terminal.lastReport(t); report != want {
		t.Errorf("report %s, want %s", report, want)
	}
	if strings.Contains(got.stdout, plantedAccessToken) {
		t.Errorf("the line carries the login: %q", got.stdout)
	}
}

func TestTheUsageRefreshStaysSilentWhateverFails(t *testing.T) {
	failures := map[string]func(*usageTerminal){
		"unauthorized":       func(terminal *usageTerminal) { terminal.usageStatus = http.StatusUnauthorized },
		"an answer of words": func(terminal *usageTerminal) { terminal.usageAnswer = "<html>" },
		"no gate":            func(terminal *usageTerminal) { terminal.withoutClient = true },
		"no home":            func(terminal *usageTerminal) { terminal.home = filepath.Join(terminal.home, "missing") },
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			terminal := terminalOnAMachineWithALogin(t)
			fail(terminal)

			terminal.expectSilentRefresh(t, "claude")

			terminal.run(t, "--harness", "claude")
			if got := terminal.lastReport(t); got != reportWithoutFable {
				t.Errorf("report %s, want %s", got, reportWithoutFable)
			}
		})
	}
}
