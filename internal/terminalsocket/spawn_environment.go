package terminalsocket

import (
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	serverURLVariable = "CUSTOMCODE_URL"
	terminalVariable  = "TERM"
	terminalType      = "xterm-256color"
)

func terminalDefaults() map[string]string {
	return map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1"}
}

func spawnEnvironment(applied []harness.Harness, token string) map[string]string {
	environment := terminalDefaults()
	environment[terminalVariable] = terminalType
	if len(applied) == 0 {
		return environment
	}
	for _, each := range applied {
		if each.SpawnEnvVar != "" {
			environment[each.SpawnEnvVar] = each.ConfigDirTargetTilde
		}
	}
	environment[terminaltoken.EnvironmentVariable] = token
	environment[serverURLVariable] = wire.ActiveEndpointSentinel
	return environment
}
