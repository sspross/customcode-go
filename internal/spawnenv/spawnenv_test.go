package spawnenv_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/machinestate"
	"github.com/sspross/customcode-go/internal/spawnenv"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	appliedHash = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	token       = "5f2b7a"
)

func environmentOn(reported wire.ConfigStates) map[string]string {
	return spawnenv.Compose(nil, machinestate.Parse(reported).Applied(), token)
}

func applied() wire.ConfigState { return wire.ConfigState{Hash: new(appliedHash)} }

func TestAFailedHarnessLosesOnlyItsOwnPointer(t *testing.T) {
	got := environmentOn(wire.ConfigStates{"claude": applied(), "pi": {Error: new("disk full")}})

	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"TERM":                             "xterm-256color",
		"CLAUDE_CONFIG_DIR":                "~/.customcode/claude",
		"CUSTOMCODE_TERMINAL_ID":           token,
		"CUSTOMCODE_URL":                   "__ACTIVE_ENDPOINT__",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v; want %v", got, want)
	}
}

func TestEveryAppliedHarnessWithASpawnVariableGetsItsPointer(t *testing.T) {
	got := environmentOn(wire.ConfigStates{
		"claude": applied(), "pi": applied(), "opencode": applied(), "codex": applied(), "antigravity": applied(),
	})

	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"TERM":                             "xterm-256color",
		"CLAUDE_CONFIG_DIR":                "~/.customcode/claude",
		"PI_CODING_AGENT_DIR":              "~/.customcode/pi",
		"OPENCODE_CONFIG_DIR":              "~/.customcode/opencode",
		"CODEX_HOME":                       "~/.customcode/codex",
		"CUSTOMCODE_TERMINAL_ID":           token,
		"CUSTOMCODE_URL":                   "__ACTIVE_ENDPOINT__",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v; want %v", got, want)
	}
}

func TestAHarnessWithoutASpawnVariableStillBringsTheTokenAndTheURL(t *testing.T) {
	got := environmentOn(wire.ConfigStates{"antigravity": applied()})

	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"TERM":                             "xterm-256color",
		"CUSTOMCODE_TERMINAL_ID":           token,
		"CUSTOMCODE_URL":                   "__ACTIVE_ENDPOINT__",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v; want %v", got, want)
	}
}

func TestNoAppliedHarnessLeavesAPlainShellWithoutATokenOrAURL(t *testing.T) {
	got := environmentOn(wire.ConfigStates{"claude": {}, "pi": {Error: new("disk full")}})

	want := map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1", "TERM": "xterm-256color"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v; want %v", got, want)
	}
}

func TestProjectVariablesOverrideTheDefaultAndNeverWhatTheSpawnSets(t *testing.T) {
	projectVariables := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "0",
		"EDITOR":                           "vim",
		"TERM":                             "dumb",
		"CLAUDE_CONFIG_DIR":                "~/elsewhere",
		"CUSTOMCODE_TERMINAL_ID":           "forged",
		"CUSTOMCODE_URL":                   "https://elsewhere.example",
	}

	got := spawnenv.Compose(projectVariables, machinestate.Parse(wire.ConfigStates{"claude": applied()}).Applied(), token)

	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "0",
		"EDITOR":                           "vim",
		"TERM":                             "xterm-256color",
		"CLAUDE_CONFIG_DIR":                "~/.customcode/claude",
		"CUSTOMCODE_TERMINAL_ID":           token,
		"CUSTOMCODE_URL":                   "__ACTIVE_ENDPOINT__",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v; want %v", got, want)
	}
}

func TestThePreviewShowsThePlaceholderWhereTheTokenGoes(t *testing.T) {
	got := spawnenv.Preview(map[string]string{"EDITOR": "vim"}, machinestate.Parse(wire.ConfigStates{"antigravity": applied()}).Applied())

	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"EDITOR":                           "vim",
		"TERM":                             "xterm-256color",
		"CUSTOMCODE_TERMINAL_ID":           "<terminal-token>",
		"CUSTOMCODE_URL":                   "__ACTIVE_ENDPOINT__",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("preview = %v; want %v", got, want)
	}
}
