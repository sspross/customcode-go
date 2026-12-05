package harness_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
)

var bothSkillDirs = []string{"skills/customcode-notebook/", "skills/customcode-parcel/"}

var expectedHarnesses = []harness.Harness{
	{
		Key:                  "claude",
		Label:                "Claude Code",
		ProbeBinary:          "claude",
		SpawnEnvVar:          "CLAUDE_CONFIG_DIR",
		ConfigDirTargetTilde: "~/.customcode/claude",
		HasTelemetryReporter: true,
		ReportsAgentState:    true,
		ReceivesSharedSkills: true,
		MinimumVersion:       "2.1.295",
		SettingsPath:         "settings.json",
		SettingsFormat:       harness.SettingsFormatJSON,
		InstructionsPath:     "CUSTOMCODE.md",
		UserInstructionsPath: "CLAUDE.md",
		InstructionsArrival:  "`@CUSTOMCODE.md` line in `CLAUDE.md` (deletable)",
		DeployOwnedDirPrefixes: []string{
			"skills/customcode-notebook/",
			"skills/customcode-parcel/",
		},
		LoginFilename: ".credentials.json",
		SeededFiles:   []string{"CLAUDE.md", "settings.json"},
	},
	{
		Key:                        "pi",
		Label:                      "Pi",
		ProbeBinary:                "pi",
		SpawnEnvVar:                "PI_CODING_AGENT_DIR",
		ConfigDirTargetTilde:       "~/.customcode/pi",
		ReportsAgentState:          true,
		ReceivesSharedSkills:       true,
		MinimumVersion:             "1.1.0",
		TrustPromptMinimumVersion:  "1.6.1",
		SettingsPath:               "settings.json",
		SettingsFormat:             harness.SettingsFormatJSON,
		InstructionsPath:           "APPEND_SYSTEM.md",
		UserInstructionsPath:       "AGENTS.md",
		InstructionsArrival:        "appended to the system prompt (no off switch)",
		DeployOwnedDirPrefixes:     bothSkillDirs,
		LoginFilename:              "auth.json",
		MachineLocalExtraFilenames: []string{"trust.json"},
		MachineLocalDirPrefixes:    []string{"sessions/"},
		SeededFiles:                []string{"AGENTS.md", "settings.json"},
	},
	{
		Key:                    "opencode",
		Label:                  "opencode",
		ProbeBinary:            "opencode",
		SpawnEnvVar:            "OPENCODE_CONFIG_DIR",
		ConfigDirTargetTilde:   "~/.customcode/opencode",
		ReportsAgentState:      true,
		ReceivesSharedSkills:   true,
		MinimumVersion:         "2.2.0",
		SettingsPath:           "opencode.json",
		SettingsFormat:         harness.SettingsFormatJSON,
		InstructionsPath:       "CUSTOMCODE.md",
		UserInstructionsPath:   "AGENTS.md",
		InstructionsArrival:    "`instructions` entry in `opencode.json` (deletable)",
		DeployOwnedDirPrefixes: bothSkillDirs,
		SeededFiles:            []string{"AGENTS.md", "opencode.json"},
	},
	{
		Key:                    "codex",
		Label:                  "Codex",
		ProbeBinary:            "codex",
		SpawnEnvVar:            "CODEX_HOME",
		ConfigDirTargetTilde:   "~/.customcode/codex",
		ReportsAgentState:      true,
		ReceivesSharedSkills:   true,
		MinimumVersion:         "0.170.0",
		MinimumIsConfirmedOnly: true,
		SettingsPath:           "config.toml",
		SettingsFormat:         harness.SettingsFormatTOML,
		InstructionsPath:       "CUSTOMCODE.md",
		UserInstructionsPath:   "AGENTS.md",
		InstructionsArrival:    "one line in `AGENTS.md` asking the agent to read it (deletable)",
		DeployOwnedDirPrefixes: bothSkillDirs,
		LoginFilename:          "auth.json",
		MachineLocalExtraFilenames: []string{
			"history.jsonl",
			"version.json",
			"installation_id",
			"session_index.jsonl",
			"external_agent_session_imports.json",
			"models_cache.json",
			"cloud-config-bundle-cache.json",
			".sandbox_migration",
		},
		MachineLocalDirPrefixes: []string{
			"sessions/",
			"archived_sessions/",
			"log/",
			"memories/",
			"memories_extensions/",
			"shell_snapshots/",
			".tmp/",
			"tmp/",
			"cache/",
			"plugins/",
			"worktrees/",
			"secrets/",
			"proxy/",
			"ipc/",
			"db-backups/",
			"app-server-daemon/",
			"thread-writer-locks/",
			"rollout-migrations/",
			"mcp-oauth-locks/",
		},
		MachineLocalSuffixes:  []string{".sqlite", ".sqlite-wal", ".sqlite-shm", ".sqlite-journal"},
		RuntimeOwnedSkillDirs: []string{".system"},
		SeededFiles:           []string{"AGENTS.md", "config.toml"},
	},
	{
		Key:                       "antigravity",
		Label:                     "Antigravity",
		ProbeBinary:               "agy",
		ConfigDirTargetTilde:      "~/.customcode/antigravity",
		ConfigDirLinkTilde:        "~/.gemini/config",
		SettingsMergeTargetTilde:  "~/.gemini/antigravity-cli/settings.json",
		HasTelemetryReporter:      true,
		ReportsAgentState:         true,
		ReceivesSharedSkills:      true,
		MinimumVersion:            "1.5.24",
		MinimumIsConfirmedOnly:    true,
		SettingsPath:              "settings.json",
		SettingsFormat:            harness.SettingsFormatJSON,
		InstructionsPath:          "rules/customcode.md",
		UserInstructionsPath:      "AGENTS.md",
		InstructionsArrival:       "always-on rule (no off switch)",
		DeployOwnedDirPrefixes:    bothSkillDirs,
		MachineLocalRootFilenames: []string{"config.json", ".migrated"},
		MachineLocalDirPrefixes:   []string{"projects/", "plugins/", "sidecars/"},
		SeededFiles:               []string{"AGENTS.md", "settings.json"},
	},
}

func TestEveryFactOfEveryHarnessIsPinned(t *testing.T) {
	actual := harness.All()
	if len(actual) != len(expectedHarnesses) {
		t.Fatalf("got %d Harnesses, want %d", len(actual), len(expectedHarnesses))
	}
	for index, expected := range expectedHarnesses {
		t.Run(expected.Key, func(t *testing.T) {
			expectedValue := reflect.ValueOf(expected)
			actualValue := reflect.ValueOf(actual[index])
			for field := range expectedValue.NumField() {
				name := expectedValue.Type().Field(field).Name
				want := expectedValue.Field(field).Interface()
				got := actualValue.Field(field).Interface()
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s = %#v, want %#v", name, got, want)
				}
			}
		})
	}
}

func TestTheNamedHarnessesAreTheOnesInTheList(t *testing.T) {
	named := []harness.Harness{
		harness.ClaudeCode, harness.Pi, harness.Opencode, harness.Codex, harness.Antigravity,
	}
	if !reflect.DeepEqual(named, harness.All()) {
		t.Fatalf("named Harnesses %v differ from All() %v", named, harness.All())
	}
}

func TestAHarnessIsFoundByItsKey(t *testing.T) {
	found, ok := harness.ByKey("antigravity")
	if !ok || found.ProbeBinary != "agy" {
		t.Fatalf("ByKey(antigravity) = %v, %v", found, ok)
	}
	if _, ok := harness.ByKey("shared"); ok {
		t.Fatal("the shared section is not a Harness")
	}
}

func TestTheProbeArgvAsksTheProbeBinaryForItsVersion(t *testing.T) {
	expected := map[string][]string{
		"claude":      {"claude", "--version"},
		"pi":          {"pi", "--version"},
		"opencode":    {"opencode", "--version"},
		"codex":       {"codex", "--version"},
		"antigravity": {"agy", "--version"},
	}
	for _, each := range harness.All() {
		if got := each.ProbeArgv(); !reflect.DeepEqual(got, expected[each.Key]) {
			t.Errorf("%s ProbeArgv() = %v, want %v", each.Key, got, expected[each.Key])
		}
	}
}

func TestAHarnessMachineLocalFilenamesStartWithItsLogin(t *testing.T) {
	expected := map[string][]string{
		"claude":   {".credentials.json"},
		"pi":       {"auth.json", "trust.json"},
		"opencode": nil,
		"codex": {
			"auth.json", "history.jsonl", "version.json", "installation_id",
			"session_index.jsonl", "external_agent_session_imports.json",
			"models_cache.json", "cloud-config-bundle-cache.json", ".sandbox_migration",
		},
		"antigravity": nil,
	}
	for _, each := range harness.All() {
		if got := each.MachineLocalFilenames(); !reflect.DeepEqual(got, expected[each.Key]) {
			t.Errorf("%s MachineLocalFilenames() = %v, want %v", each.Key, got, expected[each.Key])
		}
	}
}

func TestAHarnessOwnsOnlyItsInstructionsFile(t *testing.T) {
	expected := map[string][]string{
		"claude":      {"CUSTOMCODE.md"},
		"pi":          {"APPEND_SYSTEM.md"},
		"opencode":    {"CUSTOMCODE.md"},
		"codex":       {"CUSTOMCODE.md"},
		"antigravity": {"rules/customcode.md"},
	}
	for _, each := range harness.All() {
		if got := each.DeployOwnedFiles(); !reflect.DeepEqual(got, expected[each.Key]) {
			t.Errorf("%s DeployOwnedFiles() = %v, want %v", each.Key, got, expected[each.Key])
		}
	}
}

func TestChangingAReturnedListLeavesTheFactsUntouched(t *testing.T) {
	harness.All()[0] = harness.Harness{}
	harness.Sections()[0] = "changed"
	if harness.All()[0].Key != "claude" {
		t.Fatal("All() handed out its own backing list")
	}
	if harness.Sections()[0] != "shared" {
		t.Fatal("Sections() handed out its own backing list")
	}
}
