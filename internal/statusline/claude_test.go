package statusline_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/statusline"
)

const claudeCodePayload = `{
  "cwd": "/srv/app",
  "workspace": {"current_dir": "/srv/app"},
  "model": {"id": "claude-opus-4-8", "display_name": "Opus 4.8"},
  "effort": {"level": "high"},
  "context_window": {"total_input_tokens": 85000, "used_percentage": 42.5, "context_window_size": 200000},
  "rate_limits": {
    "five_hour": {"used_percentage": 12.0, "resets_at": 1783706400},
    "seven_day": {"used_percentage": 63.0, "resets_at": 1783987200}
  },
  "cost": {"total_cost_usd": 1.23}
}`

func machineWith(variables map[string]string) statusline.Machine {
	return statusline.Machine{
		Getenv:        func(name string) string { return variables[name] },
		HomeDirectory: "/home/dev",
	}
}

func claudeReport(t *testing.T, payload string, machine statusline.Machine, weeklyScoped ...statusline.ScopedWindow) string {
	t.Helper()
	return string(statusline.ClaudeReport([]byte(payload), machine, weeklyScoped))
}

func appliedConfigDir(t *testing.T, hashFileContent string) string {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "hash"), []byte(hashFileContent), 0o600); err != nil {
		t.Fatal(err)
	}
	return directory
}

func expectReport(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("report\n got %s\nwant %s", got, want)
	}
}

func TestClaudeReportCarriesModelEffortContextAndBothWindowsWithUTCResets(t *testing.T) {
	expectReport(t, claudeReport(t, claudeCodePayload, machineWith(nil)),
		`{"agent":"claude","model":"claude-opus-4-8","effort":"high",`+
			`"context":{"used_percentage":42.5,"total_input_tokens":85000},`+
			`"rate_limits":{"five_hour":{"used_percentage":12,"resets_at":"2026-07-10T18:00:00Z"},`+
			`"seven_day":{"used_percentage":63,"resets_at":"2026-07-14T00:00:00Z"}}}`)
}

func TestClaudeReportOfAPayloadThatIsNoObjectNamesOnlyTheAgent(t *testing.T) {
	for _, payload := range []string{"", "not json at all", "[1, 2]", "null", `{"model": {"id": "claude-op`} {
		expectReport(t, claudeReport(t, payload, machineWith(nil)), `{"agent":"claude"}`)
	}
}

func TestClaudeReportFallsBackToTheDisplayNameAndTheTopLevelEffort(t *testing.T) {
	expectReport(t, claudeReport(t, `{"model": {"display_name": "Opus 4.8"}, "effortLevel": "medium"}`, machineWith(nil)),
		`{"agent":"claude","model":"Opus 4.8","effort":"medium"}`)
	expectReport(t, claudeReport(t, `{"effort": {"level": "high"}, "effortLevel": "medium"}`, machineWith(nil)),
		`{"agent":"claude","effort":"high"}`)
}

func TestClaudeReportLeavesOutEveryValueTheIngestWouldRefuse(t *testing.T) {
	reports := map[string]string{
		`{"model": {"id": 4}, "effort": {"level": true}, "effortLevel": 3}`:            `{"agent":"claude"}`,
		`{"context_window": {"used_percentage": "42", "total_input_tokens": "85000"}}`: `{"agent":"claude"}`,
		`{"context_window": {"used_percentage": true, "total_input_tokens": null}}`:    `{"agent":"claude"}`,
		`{"context_window": {"total_input_tokens": 85000.5}}`:                          `{"agent":"claude"}`,
		`{"context_window": {"total_input_tokens": 1e300}}`:                            `{"agent":"claude"}`,
		`{"context_window": {"total_input_tokens": -1}}`:                               `{"agent":"claude"}`,
		`{"context_window": {"total_input_tokens": 85000.0}}`:                          `{"agent":"claude","context":{"total_input_tokens":85000}}`,
		`{"context_window": {"used_percentage": 0, "total_input_tokens": 0}}`:          `{"agent":"claude","context":{"used_percentage":0,"total_input_tokens":0}}`,
		`{"rate_limits": {"five_hour": {}, "seven_day": []}}`:                          `{"agent":"claude"}`,
		`{"rate_limits": {"five_hour": {"used_percentage": 40}}}`:                      `{"agent":"claude","rate_limits":{"five_hour":{"used_percentage":40}}}`,
		`{"rate_limits": {"seven_day": {"resets_at": true}}}`:                          `{"agent":"claude"}`,
		`{"rate_limits": {"seven_day": {"resets_at": "2026-07-14T00:00:00Z"}}}`:        `{"agent":"claude"}`,
		`{"rate_limits": {"seven_day": {"resets_at": 1e300}}}`:                         `{"agent":"claude"}`,
		`{"rate_limits": {"seven_day": {"resets_at": -1e300}}}`:                        `{"agent":"claude"}`,
		`{"rate_limits": {"seven_day": {"used_percentage": 5, "resets_at": 1e300}}}`:   `{"agent":"claude","rate_limits":{"seven_day":{"used_percentage":5}}}`,
		`{"rate_limits": {"seven_day": {"resets_at": 1783987200.75}}}`:                 `{"agent":"claude","rate_limits":{"seven_day":{"resets_at":"2026-07-14T00:00:00Z"}}}`,
		`{"cost": {"total_cost_usd": 1.23}, "session_id": "0b1c", "cwd": "/srv/app"}`:  `{"agent":"claude"}`,
	}
	for payload, want := range reports {
		t.Run(payload, func(t *testing.T) {
			expectReport(t, claudeReport(t, payload, machineWith(nil)), want)
		})
	}
}

func TestClaudeReportBoundsATextTakenFromThePayload(t *testing.T) {
	payload := `{"model": {"id": "` + strings.Repeat("m", 5000) + `"}, "effort": {"level": "` + strings.Repeat("e", 5000) + `"}}`
	expectReport(t, claudeReport(t, payload, machineWith(nil)),
		`{"agent":"claude","model":"`+strings.Repeat("m", 200)+`","effort":"`+strings.Repeat("e", 200)+`"}`)
}

func TestClaudeReportAttestsTheHashOfTheAppliedConfigDir(t *testing.T) {
	configDir := appliedConfigDir(t, "abc1234\n")
	expectReport(t, claudeReport(t, `{}`, machineWith(map[string]string{"CLAUDE_CONFIG_DIR": configDir})),
		`{"agent":"claude","config_hash":"abc1234"}`)
}

func TestClaudeReportReadsAConfigDirNamedFromTheHome(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".customcode", "claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".customcode", "claude", "hash"), []byte("abc1234"), 0o600); err != nil {
		t.Fatal(err)
	}
	machine := machineWith(map[string]string{"CLAUDE_CONFIG_DIR": "~/.customcode/claude"})
	machine.HomeDirectory = home
	expectReport(t, claudeReport(t, `{}`, machine), `{"agent":"claude","config_hash":"abc1234"}`)
}

func TestClaudeReportOmitsTheHashWhenTheConfigDirAttestsToNothing(t *testing.T) {
	machines := map[string]statusline.Machine{
		"no variable":       machineWith(nil),
		"no hash file":      machineWith(map[string]string{"CLAUDE_CONFIG_DIR": t.TempDir()}),
		"an empty file":     machineWith(map[string]string{"CLAUDE_CONFIG_DIR": appliedConfigDir(t, " \n")}),
		"not a hash at all": machineWith(map[string]string{"CLAUDE_CONFIG_DIR": appliedConfigDir(t, strings.Repeat("a", 5000))}),
		"a hash of words":   machineWith(map[string]string{"CLAUDE_CONFIG_DIR": appliedConfigDir(t, "abc 1234")}),
	}
	for name, machine := range machines {
		t.Run(name, func(t *testing.T) {
			expectReport(t, claudeReport(t, `{}`, machine), `{"agent":"claude"}`)
		})
	}
}

func TestClaudeReportCarriesTheModelScopedWeeklyWindowsItIsHanded(t *testing.T) {
	nine := 9.0
	fable := statusline.ScopedWindow{Label: "Fable", UsedPercentage: &nine, ResetsAt: "2026-11-26T15:00:00Z"}
	expectReport(t, claudeReport(t, `{}`, machineWith(nil), fable),
		`{"agent":"claude","rate_limits":{"weekly_scoped":[{"label":"Fable","used_percentage":9,"resets_at":"2026-11-26T15:00:00Z"}]}}`)
	expectReport(t, claudeReport(t, `{"rate_limits": {"five_hour": {"used_percentage": 40}}}`, machineWith(nil), statusline.ScopedWindow{Label: "Fable"}),
		`{"agent":"claude","rate_limits":{"five_hour":{"used_percentage":40},"weekly_scoped":[{"label":"Fable"}]}}`)
}
