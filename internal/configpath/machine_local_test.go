package configpath_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

func TestIsMachineLocalForAsksOnlyTheFactsOfThatHarness(t *testing.T) {
	cases := []struct {
		name    string
		harness harness.Harness
		path    string
		want    bool
	}{
		{"the Claude Code login", harness.ClaudeCode, ".credentials.json", true},
		{"the Claude Code login in another case", harness.ClaudeCode, ".Credentials.JSON", true},
		{"the Claude Code login below the root", harness.ClaudeCode, "plugins/x/.credentials.json", true},
		{"Pi's login is nothing to Claude Code", harness.ClaudeCode, "auth.json", false},
		{"Pi's sessions are nothing to Claude Code", harness.ClaudeCode, "sessions/a.jsonl", false},
		{"a carried file", harness.ClaudeCode, "settings.json", false},
		{"python cache is not Machine-local", harness.ClaudeCode, "skills/x/__pycache__/a.pyc", false},

		{"Pi's login", harness.Pi, "auth.json", true},
		{"Pi's trust file", harness.Pi, "trust.json", true},
		{"Pi's sessions", harness.Pi, "sessions/2026/a.jsonl", true},
		{"Pi's sessions directory itself", harness.Pi, "sessions", true},
		{"Pi's sessions written with the long s", harness.Pi, "ſessions/a.jsonl", true},
		{"a directory prefix below the root", harness.Pi, "skills/x/sessions/a", false},
		{"Codex's history is nothing to Pi", harness.Pi, "history.jsonl", false},

		{"nothing is Machine-local for opencode", harness.Opencode, "auth.json", false},

		{"Codex's login", harness.Codex, "auth.json", true},
		{"a Codex database", harness.Codex, "state_5.sqlite", true},
		{"a Codex database journal in a directory", harness.Codex, "data/logs_1.SQLITE-wal", true},
		{"a Codex directory", harness.Codex, "memories/a.md", true},
		{"Codex's carried settings", harness.Codex, "config.toml", false},

		{"Antigravity's root file", harness.Antigravity, "config.json", true},
		{"Antigravity's root file below the root", harness.Antigravity, "skills/x/config.json", false},
		{"Antigravity's projects", harness.Antigravity, "projects/a/b", true},
		{"Antigravity's carried settings", harness.Antigravity, "settings.json", false},
		{"a database is nothing to Antigravity", harness.Antigravity, "state.sqlite", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := configpath.IsMachineLocalFor(c.harness, c.path); got != c.want {
				t.Errorf("IsMachineLocalFor(%s, %q) = %v, want %v", c.harness.Key, c.path, got, c.want)
			}
		})
	}
}
