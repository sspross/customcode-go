package statusline

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

const (
	maxReportedTextRunes   = 200
	maxExactIntegerInJSON  = 1 << 53
	lastRFC3339UnixSeconds = 253402300799
)

type Machine struct {
	Getenv        func(string) string
	HomeDirectory string
}

type Report struct {
	Agent      string      `json:"agent"`
	Model      string      `json:"model,omitempty"`
	Effort     string      `json:"effort,omitempty"`
	Context    *Context    `json:"context,omitempty"`
	RateLimits *RateLimits `json:"rate_limits,omitempty"`
	ConfigHash string      `json:"config_hash,omitempty"`
}

type Context struct {
	UsedPercentage   *float64 `json:"used_percentage,omitempty"`
	TotalInputTokens *int64   `json:"total_input_tokens,omitempty"`
	WindowTokens     *int64   `json:"window_tokens,omitempty"`
}

type RateLimits struct {
	FiveHour     *Window        `json:"five_hour,omitempty"`
	SevenDay     *Window        `json:"seven_day,omitempty"`
	WeeklyScoped []ScopedWindow `json:"weekly_scoped,omitempty"`
}

type Window struct {
	UsedPercentage *float64 `json:"used_percentage,omitempty"`
	ResetsAt       string   `json:"resets_at,omitempty"`
}

type ScopedWindow struct {
	Label          string   `json:"label"`
	UsedPercentage *float64 `json:"used_percentage,omitempty"`
	ResetsAt       string   `json:"resets_at,omitempty"`
}

func (report Report) body() []byte {
	if report.Context != nil && *report.Context == (Context{}) {
		report.Context = nil
	}
	if limits := report.RateLimits; limits != nil && limits.FiveHour == nil && limits.SevenDay == nil && len(limits.WeeklyScoped) == 0 {
		report.RateLimits = nil
	}
	body, err := json.Marshal(report)
	if err != nil {
		return nil
	}
	return body
}

func reportedText(text string) string {
	runes := []rune(text)
	if len(runes) > maxReportedTextRunes {
		runes = runes[:maxReportedTextRunes]
	}
	return strings.TrimSpace(string(runes))
}

func number(fields map[string]any, name string) *float64 {
	value, isNumber := fields[name].(float64)
	if !isNumber || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}

func tokenCount(fields map[string]any, name string) *int64 {
	value := number(fields, name)
	if value == nil || *value < 0 || *value > maxExactIntegerInJSON || *value != math.Trunc(*value) {
		return nil
	}
	count := int64(*value)
	return &count
}

func unixSecondsAsUTC(fields map[string]any, name string) string {
	value := number(fields, name)
	if value == nil || *value < 0 || *value > lastRFC3339UnixSeconds {
		return ""
	}
	return time.Unix(int64(*value), 0).UTC().Format(time.RFC3339)
}
