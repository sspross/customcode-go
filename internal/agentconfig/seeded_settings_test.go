package agentconfig_test

import (
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/harness"
)

func TestTheSeededSettingsTableNamesEveryKeyWithItsValue(t *testing.T) {
	tree := fstest.MapFS{
		"claude/settings.json":   {Data: []byte(`{"tui": "default", "statusLine": {"type": "command", "refreshInterval": 10}}`)},
		"codex/config.toml":      {Data: []byte("# nothing set\n")},
		"opencode/opencode.json": {Data: []byte(`{"instructions": ["~/.customcode/opencode/CUSTOMCODE.md"], "autoupdate": false}`)},
	}

	got, err := agentconfig.SeededSettingsTable(tree, []harness.Harness{harness.ClaudeCode, harness.Codex, harness.Opencode})
	if err != nil {
		t.Fatal(err)
	}
	want := "| Harness | Seeded settings file | What the seed sets |\n| --- | --- | --- |\n" +
		"| Claude Code | `settings.json` | `statusLine.refreshInterval` = `10`<br>`statusLine.type` = `\"command\"`<br>`tui` = `\"default\"` |\n" +
		"| Codex | `config.toml` | no key |\n" +
		"| opencode | `opencode.json` | `autoupdate` = `false`<br>`instructions` = `[\"~/.customcode/opencode/CUSTOMCODE.md\"]` |\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestASeedThatDoesNotParseFailsTheTable(t *testing.T) {
	tree := fstest.MapFS{"claude/settings.json": {Data: []byte(`{`)}}
	if _, err := agentconfig.SeededSettingsTable(tree, []harness.Harness{harness.ClaudeCode}); err == nil {
		t.Fatal("want an error")
	}
}

func TestAHarnessWithoutASeededSettingsFileFailsTheTable(t *testing.T) {
	if _, err := agentconfig.SeededSettingsTable(fstest.MapFS{}, []harness.Harness{harness.Pi}); err == nil {
		t.Fatal("want an error")
	}
}
