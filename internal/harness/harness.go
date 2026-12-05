package harness

import "slices"

type SettingsFormat string

const (
	SettingsFormatJSON SettingsFormat = "json"
	SettingsFormatTOML SettingsFormat = "toml"
)

const versionFlag = "--version"

type Harness struct {
	Key                        string
	Label                      string
	ProbeBinary                string
	SpawnEnvVar                string
	ConfigDirTargetTilde       string
	ConfigDirLinkTilde         string
	SettingsMergeTargetTilde   string
	HasTelemetryReporter       bool
	ReportsAgentState          bool
	ReceivesSharedSkills       bool
	MinimumVersion             string
	MinimumIsConfirmedOnly     bool
	TrustPromptMinimumVersion  string
	SettingsPath               string
	SettingsFormat             SettingsFormat
	InstructionsPath           string
	UserInstructionsPath       string
	InstructionsArrival        string
	DeployOwnedDirPrefixes     []string
	LoginFilename              string
	MachineLocalExtraFilenames []string
	MachineLocalRootFilenames  []string
	MachineLocalDirPrefixes    []string
	MachineLocalSuffixes       []string
	RuntimeOwnedSkillDirs      []string
	SeededFiles                []string
}

func (h Harness) ProbeArgv() []string {
	return []string{h.ProbeBinary, versionFlag}
}

func (h Harness) DeployOwnedFiles() []string {
	return []string{h.InstructionsPath}
}

func (h Harness) MachineLocalFilenames() []string {
	if h.LoginFilename == "" {
		return slices.Clone(h.MachineLocalExtraFilenames)
	}
	return append([]string{h.LoginFilename}, h.MachineLocalExtraFilenames...)
}

func deployOwnedSkillDirPrefixes() []string {
	return []string{"skills/customcode-notebook/", "skills/customcode-parcel/"}
}

var ClaudeCode = Harness{
	Key:                    "claude",
	Label:                  "Claude Code",
	ProbeBinary:            "claude",
	SpawnEnvVar:            "CLAUDE_CONFIG_DIR",
	ConfigDirTargetTilde:   "~/.customcode/claude",
	HasTelemetryReporter:   true,
	ReportsAgentState:      true,
	ReceivesSharedSkills:   true,
	MinimumVersion:         "2.1.295",
	SettingsPath:           "settings.json",
	SettingsFormat:         SettingsFormatJSON,
	InstructionsPath:       "CUSTOMCODE.md",
	UserInstructionsPath:   "CLAUDE.md",
	InstructionsArrival:    "`@CUSTOMCODE.md` line in `CLAUDE.md` (deletable)",
	DeployOwnedDirPrefixes: deployOwnedSkillDirPrefixes(),
	LoginFilename:          ".credentials.json",
	SeededFiles:            []string{"CLAUDE.md", "settings.json"},
}

var Pi = Harness{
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
	SettingsFormat:             SettingsFormatJSON,
	InstructionsPath:           "APPEND_SYSTEM.md",
	UserInstructionsPath:       "AGENTS.md",
	InstructionsArrival:        "appended to the system prompt (no off switch)",
	DeployOwnedDirPrefixes:     deployOwnedSkillDirPrefixes(),
	LoginFilename:              "auth.json",
	MachineLocalExtraFilenames: []string{"trust.json"},
	MachineLocalDirPrefixes:    []string{"sessions/"},
	SeededFiles:                []string{"AGENTS.md", "settings.json"},
}

var Opencode = Harness{
	Key:                    "opencode",
	Label:                  "opencode",
	ProbeBinary:            "opencode",
	SpawnEnvVar:            "OPENCODE_CONFIG_DIR",
	ConfigDirTargetTilde:   "~/.customcode/opencode",
	ReportsAgentState:      true,
	ReceivesSharedSkills:   true,
	MinimumVersion:         "2.2.0",
	SettingsPath:           "opencode.json",
	SettingsFormat:         SettingsFormatJSON,
	InstructionsPath:       "CUSTOMCODE.md",
	UserInstructionsPath:   "AGENTS.md",
	InstructionsArrival:    "`instructions` entry in `opencode.json` (deletable)",
	DeployOwnedDirPrefixes: deployOwnedSkillDirPrefixes(),
	SeededFiles:            []string{"AGENTS.md", "opencode.json"},
}

var Codex = Harness{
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
	SettingsFormat:         SettingsFormatTOML,
	InstructionsPath:       "CUSTOMCODE.md",
	UserInstructionsPath:   "AGENTS.md",
	InstructionsArrival:    "one line in `AGENTS.md` asking the agent to read it (deletable)",
	DeployOwnedDirPrefixes: deployOwnedSkillDirPrefixes(),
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
	MachineLocalSuffixes: []string{
		".sqlite",
		".sqlite-wal",
		".sqlite-shm",
		".sqlite-journal",
	},
	RuntimeOwnedSkillDirs: []string{".system"},
	SeededFiles:           []string{"AGENTS.md", "config.toml"},
}

var Antigravity = Harness{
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
	SettingsFormat:            SettingsFormatJSON,
	InstructionsPath:          "rules/customcode.md",
	UserInstructionsPath:      "AGENTS.md",
	InstructionsArrival:       "always-on rule (no off switch)",
	DeployOwnedDirPrefixes:    deployOwnedSkillDirPrefixes(),
	MachineLocalRootFilenames: []string{"config.json", ".migrated"},
	MachineLocalDirPrefixes:   []string{"projects/", "plugins/", "sidecars/"},
	SeededFiles:               []string{"AGENTS.md", "settings.json"},
}

func All() []Harness {
	return []Harness{ClaudeCode, Pi, Opencode, Codex, Antigravity}
}

func ByKey(key string) (Harness, bool) {
	for _, each := range All() {
		if each.Key == key {
			return each, true
		}
	}
	return Harness{}, false
}
