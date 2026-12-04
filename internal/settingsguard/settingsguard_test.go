package settingsguard_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/settingsguard"
	"github.com/sspross/customcode-go/internal/store"
)

func assertFine(t *testing.T, path, text, section string) {
	t.Helper()
	if problem := settingsguard.ContentError(path, text, section); problem != "" {
		t.Errorf("ContentError(%s, %q, %s) = %q, want no refusal", path, text, section, problem)
	}
}

func assertRefusal(t *testing.T, path, text, section, want string) {
	t.Helper()
	if problem := settingsguard.ContentError(path, text, section); problem != want {
		t.Errorf("ContentError(%s, %q, %s)\n got %q\nwant %q", path, text, section, problem, want)
	}
}

func TestPiSettingsThatAreNotJSONAreRefused(t *testing.T) {
	problem := settingsguard.ContentError("settings.json", "{not json", "pi")

	const opening = "settings.json must be valid JSON: "
	if len(problem) <= len(opening) || problem[:len(opening)] != opening {
		t.Errorf("ContentError = %q, want a sentence starting %q and naming the parse error", problem, opening)
	}
}

func TestSettingsThatAreNotAJSONObjectAreRefused(t *testing.T) {
	for _, text := range []string{`[]`, `"text"`, `null`, `3`} {
		assertRefusal(t, "settings.json", text, "pi", "settings.json must be a JSON object.")
		assertRefusal(t, "opencode.json", text, "opencode", "opencode.json must be a JSON object.")
	}
}

func TestPiAndOpencodeSettingsOnlyHaveToParse(t *testing.T) {
	assertFine(t, "settings.json", `{}`, "pi")
	assertFine(t, "settings.json", `{"statusLine": {"command": "anything"}}`, "pi")
	assertFine(t, "opencode.json", `{"instructions": []}`, "opencode")
}

func TestJSONWithCommentsOrTrailingCommasIsRefused(t *testing.T) {
	for _, text := range []string{
		"{\n  // a comment\n  \"a\": 1\n}",
		"{ /* a comment */ \"a\": 1 }",
		`{"a": 1,}`,
	} {
		for _, target := range []struct{ path, section string }{
			{"settings.json", "pi"},
			{"opencode.json", "opencode"},
			{"settings.json", "claude"},
			{"settings.json", "antigravity"},
		} {
			problem := settingsguard.ContentError(target.path, text, target.section)
			if !strings.HasPrefix(problem, target.path+" must be valid JSON: ") {
				t.Errorf("ContentError(%s, %q, %s) = %q, want a JSON refusal", target.path, text, target.section, problem)
			}
		}
	}
}

func TestOnlyAHarnessesOwnSettingsPathIsGuarded(t *testing.T) {
	assertFine(t, "opencode.json", "not json", "pi")
	assertFine(t, "settings.json", "not json", "opencode")
	assertFine(t, "settings.json", "not json", "codex")
	assertFine(t, "nested/settings.json", "not json", "claude")
	assertFine(t, "CLAUDE.md", "not json", "claude")
	assertFine(t, "settings.json", "not json", "no-such-section")
}

func TestCodexSettingsMustParseAsTOML(t *testing.T) {
	assertFine(t, "config.toml", "", "codex")
	assertFine(t, "config.toml", "# only a comment\n", "codex")
	assertFine(t, "config.toml", "model = \"gpt\"\n\n[tui]\nnotifications = true\n", "codex")
	assertFine(t, "config.toml", "{}", "pi")

	problem := settingsguard.ContentError("config.toml", "model = \n", "codex")
	if !strings.HasPrefix(problem, "config.toml must be valid TOML: ") || len(problem) < 40 {
		t.Errorf("ContentError = %q, want a TOML refusal naming the parse error", problem)
	}
	if strings.Contains(problem, "\n") {
		t.Errorf("the refusal spans several lines: %q", problem)
	}
	if problem := settingsguard.ContentError("config.toml", `{"a": 1}`, "codex"); !strings.HasPrefix(problem, "config.toml must be valid TOML: ") {
		t.Errorf("JSON in config.toml: ContentError = %q, want a TOML refusal", problem)
	}
}

const (
	claudeReporter      = "~/.customcode/outpost/outpost statusline --harness claude"
	antigravityReporter = "~/.customcode/outpost/outpost statusline --harness antigravity"

	claudeCommandRefusal = "statusLine.command must run Claude Code's own Telemetry reporter, " + claudeReporter +
		" (the path may also start with $HOME or be absolute). Any other command leaves every Claude Code " +
		"Terminal without Telemetry, or reports it through another Harness's reporter."
	antigravityCommandRefusal = "statusLine.command must run Antigravity's own Telemetry reporter, " + antigravityReporter +
		" (the path may also start with $HOME or be absolute). Any other command leaves every Antigravity " +
		"Terminal without Telemetry, or reports it through another Harness's reporter."
	sharedSettingsHint = " A shared settings.json reaches Claude Code, Pi and Antigravity, and no one command " +
		"runs both reporters: keep settings.json in each Harness's own section instead."
)

func settingsRunning(command string) string {
	encoded, err := json.Marshal(map[string]any{"statusLine": map[string]any{"type": "command", "command": command}})
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func TestTheSeededSettingsPassTheirOwnGuard(t *testing.T) {
	shipped, err := agentconfig.Load(agentconfig.Tree())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	guarded := 0
	for _, each := range harness.All() {
		for _, seed := range shipped.Seeds[each.Key] {
			if seed.Path == each.SettingsPath {
				guarded++
			}
			assertFine(t, seed.Path, seed.Content, seed.Section)
		}
	}
	if guarded != len(harness.All()) {
		t.Errorf("%d seeded settings files went through the guard, want one per Harness", guarded)
	}
	for _, file := range shipped.DeployOwned {
		assertFine(t, file.Path, file.Content, file.Section)
	}
}

func TestSettingsOfAReportingHarnessMustKeepTheirStatusLineObject(t *testing.T) {
	const claudeRefusal = "settings.json must keep its statusLine object. It runs the Outpost's Telemetry " +
		"reporter for Claude Code, and without it no Claude Code Terminal shows Telemetry."
	for _, text := range []string{`{}`, `{"statusLine": "` + claudeReporter + `"}`, `{"statusLine": null}`, `{"statusline": {}}`} {
		assertRefusal(t, "settings.json", text, "claude", claudeRefusal)
	}
	assertRefusal(t, "settings.json", `{}`, "antigravity",
		"settings.json must keep its statusLine object. It runs the Outpost's Telemetry "+
			"reporter for Antigravity, and without it no Antigravity Terminal shows Telemetry.")
}

func TestTheReporterCommandIsAcceptedInEverySpellingOfTheOutpostBinary(t *testing.T) {
	for _, command := range []string{
		claudeReporter,
		"$HOME/.customcode/outpost/outpost statusline --harness claude",
		"${HOME}/.customcode/outpost/outpost statusline --harness claude",
		`"$HOME/.customcode/outpost/outpost" statusline --harness claude`,
		"/home/dev/.customcode/outpost/outpost statusline --harness claude",
		"'/Users/dev/.customcode/outpost/outpost' statusline --harness=claude",
		"~/.customcode/outpost/outpost  statusline  --harness 'claude'",
		"~/.customcode/outpost/outpost statusline --harness claude 2>/dev/null",
		"sh -c '~/.customcode/outpost/outpost statusline --harness claude; true'",
	} {
		assertFine(t, "settings.json", settingsRunning(command), "claude")
	}
	assertFine(t, "settings.json", settingsRunning(antigravityReporter), "antigravity")
	assertFine(t, "settings.json", settingsRunning("$HOME/.customcode/outpost/outpost statusline --harness antigravity"), "antigravity")
}

func TestACommandThatDoesNotRunTheOwnReporterIsRefused(t *testing.T) {
	for _, command := range []string{
		"",
		"echo hello",
		"python3 ~/.customcode/claude/statusline.py",
		"$CLAUDE_CONFIG_DIR/statusline.py",
		"~/.customcode/outpost/outpost",
		"~/.customcode/outpost/outpost statusline",
		"~/.customcode/outpost/outpost statusline --harness",
		"~/.customcode/outpost/outpost statusline --harness claude-next",
		"~/.customcode/outpost/outpost statusline --harness claude.old",
		"~/.customcode/outpost/outpost statusline --harness pi",
		"~/.customcode/outpost/outpost-old statusline --harness claude",
		"~/.customcode/outpost/outpost run --harness claude",
		"outpost statusline --harness claude",
		"~/bin/outpost statusline --harness claude",
	} {
		assertRefusal(t, "settings.json", settingsRunning(command), "claude", claudeCommandRefusal)
	}
	for _, text := range []string{
		`{"statusLine": {}}`,
		`{"statusLine": {"command": null}}`,
		`{"statusLine": {"command": 7}}`,
		`{"statusLine": {"command": ["` + claudeReporter + `"]}}`,
		`{"statusLine": {"Command": "` + claudeReporter + `"}}`,
	} {
		assertRefusal(t, "settings.json", text, "claude", claudeCommandRefusal)
	}
}

func TestOneHarnessesReporterCommandIsRefusedInTheOthersSettings(t *testing.T) {
	assertRefusal(t, "settings.json", settingsRunning(claudeReporter), "antigravity", antigravityCommandRefusal)
	assertRefusal(t, "settings.json", settingsRunning(antigravityReporter), "claude", claudeCommandRefusal)
}

func TestACommandThatAlsoRunsTheOtherHarnessesReporterIsRefused(t *testing.T) {
	both := claudeReporter + "; " + antigravityReporter
	assertRefusal(t, "settings.json", settingsRunning(both), "claude", claudeCommandRefusal)
	assertRefusal(t, "settings.json", settingsRunning(both), "antigravity", antigravityCommandRefusal)
}

func TestASharedSettingsFileIsRefusedWithTheOwnSectionHint(t *testing.T) {
	assertRefusal(t, "settings.json", settingsRunning(claudeReporter), "shared", antigravityCommandRefusal+sharedSettingsHint)
	assertRefusal(t, "settings.json", settingsRunning(antigravityReporter), "shared", claudeCommandRefusal+sharedSettingsHint)
	assertRefusal(t, "settings.json", settingsRunning(claudeReporter+"; "+antigravityReporter), "shared",
		claudeCommandRefusal+sharedSettingsHint)
	assertRefusal(t, "settings.json", settingsRunning("echo"), "shared", claudeCommandRefusal+sharedSettingsHint)
}

func TestSharedFilesAreGuardedForEveryHarnessTheyReach(t *testing.T) {
	assertFine(t, "opencode.json", `{}`, "shared")
	assertFine(t, "config.toml", "model = \"gpt\"\n", "shared")
	assertRefusal(t, "opencode.json", `[]`, "shared", "opencode.json must be a JSON object.")
	if problem := settingsguard.ContentError("config.toml", "model = \n", "shared"); !strings.HasPrefix(problem, "config.toml must be valid TOML: ") {
		t.Errorf("shared config.toml: ContentError = %q, want a TOML refusal", problem)
	}
	if problem := settingsguard.ContentError("settings.json", "not json", "shared"); !strings.HasPrefix(problem, "settings.json must be valid JSON: ") {
		t.Errorf("shared settings.json: ContentError = %q, want a JSON refusal", problem)
	}
}

func TestTheRefusalNamesTheCommandTheSeedsCarry(t *testing.T) {
	if got := outpostpath.ReporterCommand(harness.ClaudeCode.Key); got != claudeReporter {
		t.Errorf("ReporterCommand(claude) = %q, the refusal names %q", got, claudeReporter)
	}
	if got := outpostpath.ReporterCommand(harness.Antigravity.Key); got != antigravityReporter {
		t.Errorf("ReporterCommand(antigravity) = %q, the refusal names %q", got, antigravityReporter)
	}
}

func TestTheStoreRefusesASaveAndACreateTheGuardRefuses(t *testing.T) {
	opened, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	config := configstore.New(opened)
	config.GuardContent(settingsguard.ContentError)

	assertStoreRefusal := func(err error, want string) {
		t.Helper()
		var refused *configstore.Refused
		if !errors.As(err, &refused) || refused.Status != 422 || refused.Sentence != want {
			t.Errorf("got %v, want a 422 saying %q", err, want)
		}
	}
	assertStoreRefusal(config.Create(context.Background(), "settings.json", settingsRunning(claudeReporter), "antigravity"),
		antigravityCommandRefusal)
	if err := config.Create(context.Background(), "settings.json", settingsRunning(antigravityReporter), "antigravity"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	assertStoreRefusal(config.Save(context.Background(), "settings.json", settingsRunning(claudeReporter), "antigravity"),
		antigravityCommandRefusal)
	stored, _, err := config.File(context.Background(), "settings.json", "antigravity")
	if err != nil || stored.Content != settingsRunning(antigravityReporter) {
		t.Errorf("stored %q (%v), want the accepted content kept", stored.Content, err)
	}
}
