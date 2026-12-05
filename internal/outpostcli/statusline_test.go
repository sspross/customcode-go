package outpostcli_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/statusline"
)

const (
	claudeCodePayload = `{
  "session_id": "0b1c",
  "cwd": "/home/dev/projects/app",
  "model": {"id": "claude-opus-4-7", "display_name": "Opus"},
  "workspace": {"current_dir": "/home/dev/projects/app/web", "project_dir": "/home/dev/projects/app"},
  "effort": {"level": "high"},
  "context_window": {"used_percentage": 42.9, "total_input_tokens": 85800},
  "rate_limits": {"five_hour": {"used_percentage": 12, "resets_at": 1796400000}}
}`
	antigravityPayload = `{
  "cwd": "/home/dev/projects/site",
  "account": {"email": "dev@customcode.example.com"},
  "model": {"display_name": "Gemini 3 Pro", "effort": "high"},
  "context_window": {"used_percentage": 7, "total_input_tokens": 70000, "context_window_size": 1000000},
  "quota": {"gemini-pro-5h": {"remaining_fraction": 0.8, "reset_time": "2026-12-04T18:00:00Z"}}
}`
)

type statuslineRun struct {
	stdout   string
	stderr   string
	exitCode int
}

type startedSender struct {
	harnessKey string
	report     string
}

type statuslineMachine struct {
	stdin         io.Reader
	homeDirectory func() (string, error)
	variables     map[string]string
	senderFailure error
	weeklyScoped  func() []statusline.ScopedWindow
	started       []startedSender
	enrolledAt    []string
}

func (machine *statuslineMachine) run(args ...string) statuslineRun {
	if machine.homeDirectory == nil {
		machine.homeDirectory = func() (string, error) { return "/home/dev", nil }
	}
	var stdout, stderr bytes.Buffer
	command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{
		Stdin:         machine.stdin,
		HomeDirectory: machine.homeDirectory,
		Getenv:        func(name string) string { return machine.variables[name] },
		StartSender: func(harnessKey string, report []byte) error {
			machine.started = append(machine.started, startedSender{harnessKey: harnessKey, report: string(report)})
			return machine.senderFailure
		},
		ClaudeWeeklyScopedLimits: machine.weeklyScoped,
		EnrolledEndpoints: func() []string {
			if machine.enrolledAt != nil {
				return machine.enrolledAt
			}
			return []string{"https://customcode.example.com"}
		},
	})
	exitCode := command.Run(args, &stdout, &stderr)
	return statuslineRun{stdout: stdout.String(), stderr: stderr.String(), exitCode: exitCode}
}

func runStatusline(stdin io.Reader, args ...string) statuslineRun {
	machine := &statuslineMachine{stdin: stdin}
	return machine.run(args...)
}

func expectLine(t *testing.T, got statuslineRun, want string) {
	t.Helper()
	if got.exitCode != 0 || got.stdout != want || got.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", got.exitCode, got.stdout, got.stderr, want)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("stdin is closed")
}

func TestTheStatuslineCommandCarriesTheNameTheSeededSettingsRun(t *testing.T) {
	command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{})
	if command.Name != "statusline" {
		t.Errorf("Name = %q, want %q", command.Name, "statusline")
	}
	listed := false
	for _, registered := range outpostcli.Commands() {
		listed = listed || registered.Name == "statusline"
	}
	if !listed {
		t.Error("the Outpost does not list the statusline command")
	}
}

func TestStatuslinePrintsModelContextUseAndDirectoryForAClaudeCodePayload(t *testing.T) {
	expectLine(t, runStatusline(strings.NewReader(claudeCodePayload), "--harness", "claude"), "claude-opus-4-7 · 42% · web\n")
}

func TestStatuslinePrintsTheSameLineShapeForAnAntigravityPayload(t *testing.T) {
	expectLine(t, runStatusline(strings.NewReader(antigravityPayload), "--harness", "antigravity"), "Gemini 3 Pro · 7% · site\n")
}

func TestStatuslineAcceptsTheHarnessFlagWithAnEqualsSign(t *testing.T) {
	expectLine(t, runStatusline(strings.NewReader(claudeCodePayload), "--harness=claude"), "claude-opus-4-7 · 42% · web\n")
}

func TestStatuslineStillPrintsALineAndExitsZeroOnInputThatIsNotAPayload(t *testing.T) {
	inputs := map[string]io.Reader{
		"empty":           strings.NewReader(""),
		"not JSON":        strings.NewReader("\x00\xff garbage {{{"),
		"truncated":       strings.NewReader(`{"model": {"id": "claude-op`),
		"a JSON array":    strings.NewReader(`[1, 2, 3]`),
		"a JSON string":   strings.NewReader(`"payload"`),
		"null":            strings.NewReader(`null`),
		"unreadable":      failingReader{},
		"trailing object": strings.NewReader(`{} {}`),
	}
	for name, stdin := range inputs {
		t.Run(name, func(t *testing.T) {
			expectLine(t, runStatusline(stdin, "--harness", "claude"), "0% · .\n")
		})
	}
}

func TestStatuslineSkipsEveryFieldOfTheWrongType(t *testing.T) {
	payload := `{"model": "opus", "workspace": [], "cwd": 7, "context_window": {"used_percentage": "half"}}`
	expectLine(t, runStatusline(strings.NewReader(payload), "--harness", "claude"), "0% · .\n")

	payload = `{"model": {"id": 4, "display_name": true}, "workspace": {"current_dir": {}}, "context_window": {"used_percentage": true}}`
	expectLine(t, runStatusline(strings.NewReader(payload), "--harness", "antigravity"), "0% · .\n")
}

func TestStatuslineNamesTheDirectoryByItsLastSegment(t *testing.T) {
	lines := map[string]string{
		`{"workspace": {"current_dir": "/home/dev"}}`:            "0% · ~\n",
		`{"workspace": {"current_dir": "/home/dev/"}}`:           "0% · ~\n",
		`{"cwd": "/home/dev/projects/app"}`:                      "0% · app\n",
		`{"workspace": {"current_dir": ""}, "cwd": "/srv/app/"}`: "0% · app\n",
		`{"cwd": "/"}`: "0% · /\n",
		`{"workspace": {"current_dir": "/srv/a"}, "cwd": "/srv/b"}`:      "0% · a\n",
		`{"workspace": {"current_dir": "/home/developer"}}`:              "0% · developer\n",
		`{"context_window": {"used_percentage": 99.99}, "cwd": "/srv"}`:  "99% · srv\n",
		`{"context_window": {"used_percentage": 1e300}, "cwd": "/srv"}`:  "100% · srv\n",
		`{"context_window": {"used_percentage": -3.5}, "cwd": "/srv"}`:   "0% · srv\n",
		`{"context_window": {"used_percentage": 100}, "cwd": "/srv"}`:    "100% · srv\n",
		`{"context_window": {"used_percentage": null}, "cwd": "/srv"}`:   "0% · srv\n",
		`{"model": {"id": "", "display_name": "Opus"}, "cwd": "/srv"}`:   "Opus · 0% · srv\n",
		`{"model": {"id": "  ", "display_name": "Opus"}, "cwd": "/srv"}`: "Opus · 0% · srv\n",
	}
	for payload, want := range lines {
		t.Run(payload, func(t *testing.T) {
			expectLine(t, runStatusline(strings.NewReader(payload), "--harness", "claude"), want)
		})
	}
}

func TestStatuslinePrintsNoControlCharacterFromThePayload(t *testing.T) {
	payload := `{"model": {"id": "opus\u001b[31m\nred"}, "cwd": "/srv/a\u0007b\r\u009bc d"}`
	expectLine(t, runStatusline(strings.NewReader(payload), "--harness", "claude"), "opus[31mred · 0% · abcd\n")
}

func TestStatuslineReadsOnlyTheStartOfAnEndlessInput(t *testing.T) {
	endless := io.MultiReader(strings.NewReader(`{"cwd": "/srv/app", "padding": "`), endlessReader{})
	expectLine(t, runStatusline(endless, "--harness", "claude"), "0% · .\n")
}

type endlessReader struct{}

func (endlessReader) Read(buffer []byte) (int, error) {
	for index := range buffer {
		buffer[index] = 'a'
	}
	return len(buffer), nil
}

func TestStatuslinePrintsALineWhenTheHomeDirectoryIsUnknown(t *testing.T) {
	machine := &statuslineMachine{
		stdin:         strings.NewReader(`{"cwd": "/home/dev"}`),
		homeDirectory: func() (string, error) { return "", errors.New("$HOME is not defined") },
	}
	expectLine(t, machine.run("--harness", "claude"), "0% · dev\n")
}

func TestStatuslineRefusesACallThatNamesNoReportingHarness(t *testing.T) {
	calls := [][]string{
		{},
		{"--harness"},
		{"--harness", "codex"},
		{"--harness", "no-such-harness"},
		{"--harness", "claude", "extra"},
		{"--no-such-flag"},
		{"claude"},
	}
	for _, args := range calls {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			got := runStatusline(strings.NewReader(claudeCodePayload), args...)
			if got.exitCode != 2 || got.stdout != "" || got.stderr != "Usage: outpost statusline --harness claude|antigravity\n" {
				t.Errorf("exit code %d, stdout %q, stderr %q", got.exitCode, got.stdout, got.stderr)
			}
		})
	}
}
