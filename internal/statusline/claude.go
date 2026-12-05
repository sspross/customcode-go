package statusline

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

const maxHashFileBytes = 256

func ClaudeReport(payload []byte, machine Machine, weeklyScoped []ScopedWindow) []byte {
	fields := object(payload)
	contextWindow := section(fields, "context_window")
	rateLimits := section(fields, "rate_limits")
	return Report{
		Agent:  harness.ClaudeCode.Key,
		Model:  reportedText(modelName(fields)),
		Effort: reportedText(claudeEffort(fields)),
		Context: &Context{
			UsedPercentage:   number(contextWindow, "used_percentage"),
			TotalInputTokens: tokenCount(contextWindow, "total_input_tokens"),
		},
		RateLimits: &RateLimits{
			FiveHour:     claudeWindow(section(rateLimits, "five_hour")),
			SevenDay:     claudeWindow(section(rateLimits, "seven_day")),
			WeeklyScoped: weeklyScoped,
		},
		ConfigHash: appliedConfigHash(machine, harness.ClaudeCode),
	}.body()
}

func claudeEffort(fields map[string]any) string {
	if level := printable(section(fields, "effort"), "level"); level != "" {
		return level
	}
	return printable(fields, "effortLevel")
}

func claudeWindow(fields map[string]any) *Window {
	window := Window{
		UsedPercentage: number(fields, "used_percentage"),
		ResetsAt:       unixSecondsAsUTC(fields, "resets_at"),
	}
	if window == (Window{}) {
		return nil
	}
	return &window
}

func appliedConfigHash(machine Machine, reporting harness.Harness) string {
	configDir := machine.Getenv(reporting.SpawnEnvVar)
	if configDir == "" {
		return ""
	}
	if configDir == "~" || strings.HasPrefix(configDir, "~/") {
		configDir = filepath.Join(machine.HomeDirectory, configDir[1:])
	}
	file, err := os.Open(filepath.Join(configDir, configpath.ReservedRootName))
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxHashFileBytes+1))
	if err != nil || len(content) > maxHashFileBytes {
		return ""
	}
	hash := strings.TrimSpace(string(content))
	if strings.ContainsFunc(hash, isNoHashCharacter) {
		return ""
	}
	return hash
}

func isNoHashCharacter(character rune) bool {
	return (character < '0' || character > '9') && (character < 'a' || character > 'z') && (character < 'A' || character > 'Z')
}
