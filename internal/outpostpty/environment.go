package outpostpty

import (
	"strings"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	shellVariable    = "SHELL"
	fallbackShell    = "/bin/sh"
	homeVariableText = "$HOME"
)

func expandTilde(value, homeDirectory string) string {
	if value == "~" {
		return homeDirectory
	}
	if strings.HasPrefix(value, "~/") {
		return homeDirectory + value[1:]
	}
	return value
}

func expandEnvValue(value, homeDirectory, activeEndpoint string) string {
	if value == wire.ActiveEndpointSentinel {
		return activeEndpoint
	}
	if strings.HasPrefix(value, homeVariableText) {
		return homeDirectory + value[len(homeVariableText):]
	}
	return expandTilde(value, homeDirectory)
}

func composeEnv(own []string, overlay map[string]string, homeDirectory, activeEndpoint string) []string {
	composed := make([]string, 0, len(own)+len(overlay))
	for _, entry := range own {
		name, _, _ := strings.Cut(entry, "=")
		if _, overlaid := overlay[name]; !overlaid {
			composed = append(composed, entry)
		}
	}
	for name, value := range overlay {
		composed = append(composed, name+"="+expandEnvValue(value, homeDirectory, activeEndpoint))
	}
	return composed
}

func shellOf(own []string) string {
	for _, entry := range own {
		name, value, _ := strings.Cut(entry, "=")
		if name == shellVariable && value != "" {
			return value
		}
	}
	return fallbackShell
}
