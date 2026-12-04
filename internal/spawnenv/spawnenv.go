package spawnenv

import (
	"maps"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	ServerURLVariable = "CUSTOMCODE_URL"
	TerminalVariable  = "TERM"
	TerminalType      = "xterm-256color"
	PreviewShell      = "$SHELL -l"
)

func terminalDefaults() map[string]string {
	return map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1"}
}

func IsReserved(name string) bool {
	if name == TerminalVariable || name == terminaltoken.EnvironmentVariable || name == ServerURLVariable {
		return true
	}
	for _, each := range harness.All() {
		if each.SpawnEnvVar != "" && each.SpawnEnvVar == name {
			return true
		}
	}
	return false
}

func Compose(projectVariables map[string]string, applied []harness.Harness, token string) map[string]string {
	environment := terminalDefaults()
	maps.Copy(environment, projectVariables)
	environment[TerminalVariable] = TerminalType
	if len(applied) == 0 {
		return environment
	}
	for _, each := range applied {
		if each.SpawnEnvVar != "" {
			environment[each.SpawnEnvVar] = each.ConfigDirTargetTilde
		}
	}
	environment[terminaltoken.EnvironmentVariable] = token
	environment[ServerURLVariable] = wire.ActiveEndpointSentinel
	return environment
}

func Preview(maskedProjectVariables map[string]string, applied []harness.Harness) map[string]string {
	return Compose(maskedProjectVariables, applied, terminaltoken.Placeholder)
}
