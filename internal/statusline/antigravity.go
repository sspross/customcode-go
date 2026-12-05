package statusline

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	antigravityFiveHourKeySuffix    = "-5h"
	antigravityWeeklyKeySuffix      = "-weekly"
	antigravityMaxHashFileBytes     = 256
	antigravityResetTimeNoOffset    = "2006-01-02T15:04:05"
	antigravityHomePrefixOfATildeIn = "~/"
)

var antigravityFractionalSeconds = regexp.MustCompile(`\.\d+`)

func AntigravityReport(payload []byte, machine Machine) []byte {
	fields := object(payload)
	quota := section(fields, "quota")
	return Report{
		Agent:   harness.Antigravity.Key,
		Model:   reportedText(modelName(fields)),
		Effort:  reportedText(printable(section(fields, "model"), "effort")),
		Context: antigravityContext(section(fields, "context_window")),
		RateLimits: &RateLimits{
			FiveHour: antigravityTightestWindow(quota, antigravityFiveHourKeySuffix),
			SevenDay: antigravityTightestWindow(quota, antigravityWeeklyKeySuffix),
		},
		ConfigHash: antigravityAppliedConfigHash(machine.HomeDirectory),
	}.body()
}

func antigravityContext(contextWindow map[string]any) *Context {
	size := number(contextWindow, "context_window_size")
	if size != nil && *size == 0 {
		return nil
	}
	context := Context{
		UsedPercentage:   number(contextWindow, "used_percentage"),
		TotalInputTokens: tokenCount(contextWindow, "total_input_tokens"),
	}
	if size != nil && *size > 0 {
		context.WindowTokens = tokenCount(contextWindow, "context_window_size")
	}
	return &context
}

func antigravityTightestWindow(quota map[string]any, keySuffix string) *Window {
	var tightest map[string]any
	tightestRemaining := math.Inf(1)
	for key, value := range quota {
		window, isWindow := value.(map[string]any)
		if !isWindow || !strings.HasSuffix(key, keySuffix) {
			continue
		}
		if remaining := number(window, "remaining_fraction"); remaining != nil && (tightest == nil || *remaining < tightestRemaining) {
			tightest, tightestRemaining = window, *remaining
		}
	}
	if tightest == nil {
		return nil
	}
	usedPercentage := math.Round(min(max((1-tightestRemaining)*100, 0), 100)*100) / 100
	return &Window{UsedPercentage: &usedPercentage, ResetsAt: antigravityResetsAt(tightest["reset_time"])}
}

func antigravityResetsAt(resetTime any) string {
	text, isText := resetTime.(string)
	if !isText {
		return ""
	}
	text = antigravityFractionalSeconds.ReplaceAllString(strings.TrimSpace(text), "")
	if parsed, err := time.Parse(time.RFC3339, text); err == nil {
		return parsed.Format(time.RFC3339)
	}
	if parsed, err := time.Parse(antigravityResetTimeNoOffset, text); err == nil {
		return parsed.UTC().Format(time.RFC3339)
	}
	return ""
}

func antigravityAppliedConfigHash(homeDirectory string) string {
	appliedConfigDir, underHome := strings.CutPrefix(harness.Antigravity.ConfigDirTargetTilde, antigravityHomePrefixOfATildeIn)
	if homeDirectory == "" || !underHome {
		return ""
	}
	file, err := os.Open(filepath.Join(homeDirectory, filepath.FromSlash(appliedConfigDir), configpath.ReservedRootName))
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, antigravityMaxHashFileBytes+1))
	if err != nil || len(content) > antigravityMaxHashFileBytes {
		return ""
	}
	hash := strings.TrimSpace(string(content))
	if strings.ContainsFunc(hash, antigravityIsNoHashCharacter) {
		return ""
	}
	return hash
}

func antigravityIsNoHashCharacter(character rune) bool {
	return (character < '0' || character > '9') && (character < 'a' || character > 'z') && (character < 'A' || character > 'Z')
}
