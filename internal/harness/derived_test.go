package harness_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
)

func assertList(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestTheSectionsAreTheSharedOnePlusEveryHarness(t *testing.T) {
	if harness.SharedSection != "shared" {
		t.Fatalf("SharedSection = %q", harness.SharedSection)
	}
	assertList(t, "Sections()", harness.Sections(),
		[]string{"shared", "claude", "pi", "opencode", "codex", "antigravity"})
}

func TestTheSpawnVariablesComeOnlyFromHarnessesThatHaveOne(t *testing.T) {
	assertList(t, "SpawnEnvVars()", harness.SpawnEnvVars(),
		[]string{"CLAUDE_CONFIG_DIR", "PI_CODING_AGENT_DIR", "OPENCODE_CONFIG_DIR", "CODEX_HOME"})
}

func TestTheMachineLocalUnionsHoldEachNameOnce(t *testing.T) {
	assertList(t, "MachineLocalFilenames()", harness.MachineLocalFilenames(), []string{
		".credentials.json", "auth.json", "trust.json", "history.jsonl", "version.json",
		"installation_id", "session_index.jsonl", "external_agent_session_imports.json",
		"models_cache.json", "cloud-config-bundle-cache.json", ".sandbox_migration",
	})
	assertList(t, "MachineLocalRootFilenames()", harness.MachineLocalRootFilenames(),
		[]string{"config.json", ".migrated"})
	assertList(t, "MachineLocalDirPrefixes()", harness.MachineLocalDirPrefixes(), []string{
		"sessions/", "archived_sessions/", "log/", "memories/", "memories_extensions/",
		"shell_snapshots/", ".tmp/", "tmp/", "cache/", "plugins/", "worktrees/", "secrets/",
		"proxy/", "ipc/", "db-backups/", "app-server-daemon/", "thread-writer-locks/",
		"rollout-migrations/", "mcp-oauth-locks/", "projects/", "sidecars/",
	})
	assertList(t, "MachineLocalSuffixes()", harness.MachineLocalSuffixes(),
		[]string{".sqlite", ".sqlite-wal", ".sqlite-shm", ".sqlite-journal"})
	assertList(t, "RuntimeOwnedSkillDirs()", harness.RuntimeOwnedSkillDirs(), []string{".system"})
}

func TestTheDeployOwnedSetIsSevenUnits(t *testing.T) {
	expected := []harness.DeployOwnedUnit{
		{Section: "shared", Path: "skills/customcode-notebook/", IsDirectory: true},
		{Section: "shared", Path: "skills/customcode-parcel/", IsDirectory: true},
		{Section: "claude", Path: "CUSTOMCODE.md"},
		{Section: "pi", Path: "APPEND_SYSTEM.md"},
		{Section: "opencode", Path: "CUSTOMCODE.md"},
		{Section: "codex", Path: "CUSTOMCODE.md"},
		{Section: "antigravity", Path: "rules/customcode.md"},
	}
	if got := harness.DeployOwnedUnits(); !reflect.DeepEqual(got, expected) {
		t.Fatalf("DeployOwnedUnits() = %v, want %v", got, expected)
	}
}

func TestOnlyClaudeCodeAndAntigravityReportTelemetry(t *testing.T) {
	var reporting []string
	for _, each := range harness.All() {
		if each.HasTelemetryReporter {
			reporting = append(reporting, each.Key)
		}
	}
	assertList(t, "Harnesses with a Telemetry reporter", reporting, []string{"claude", "antigravity"})
}
