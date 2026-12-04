package statusline

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	ClaudeUsageHost = "api.anthropic.com"

	claudeUsageURL                 = "https://" + ClaudeUsageHost + "/api/oauth/usage"
	claudeUsageBeta                = "oauth-2025-04-20"
	claudeUsageUserAgent           = "customcode-statusline"
	claudeUsageTimeoutSeconds      = 10
	claudeUsageRefreshSpanSeconds  = 300
	claudeUsageMaxAgeSeconds       = 1800
	claudeUsageScopedKind          = "weekly_scoped"
	claudeUsageMaxScopedWindows    = 4
	claudeUsageMaxLabelRunes       = 40
	claudeUsageMaxAnswerBytes      = 1 << 20
	claudeUsageMaxCacheBytes       = 64 << 10
	claudeUsageMaxCredentialsBytes = 1 << 20
	claudeCredentialsFileName      = ".credentials.json"
	claudeUsageCacheFileName       = "claude-usage.json"
	claudeUsageAttemptFileName     = "claude-usage.attempt"
	cacheHomeVariable              = "XDG_CACHE_HOME"
	cacheDirectoryName             = "customcode"
	privateDirectoryMode           = 0o700
	privateFileMode                = 0o600
)

type ClaudeUsage struct {
	Machine Machine
	Now     time.Time
}

type claudeUsageCache struct {
	FetchedAtUnixSeconds float64        `json:"fetched_at"`
	WeeklyScoped         []ScopedWindow `json:"weekly_scoped"`
}

func ClaudeUsageClient() (*http.Client, error) {
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		return nil, fmt.Errorf("claude usage: %w", err)
	}
	return gate.HTTPClient(), nil
}

func (usage ClaudeUsage) CachedWeeklyScopedLimits() []ScopedWindow {
	content, readable := readBounded(filepath.Join(usage.cacheDirectory(), claudeUsageCacheFileName), claudeUsageMaxCacheBytes)
	if !readable {
		return nil
	}
	cache := object(content)
	fetchedAt := number(cache, "fetched_at")
	if fetchedAt == nil || usage.unixSeconds()-*fetchedAt > claudeUsageMaxAgeSeconds {
		return nil
	}
	cached, _ := cache["weekly_scoped"].([]any)
	var windows []ScopedWindow
	for _, entry := range cached {
		fields, _ := entry.(map[string]any)
		text, _ := fields["resets_at"].(string)
		windows = appendScopedWindow(windows, printable(fields, "label"), number(fields, "used_percentage"), text)
	}
	return windows
}

func (usage ClaudeUsage) ClaimRefresh() bool {
	attemptPath := filepath.Join(usage.cacheDirectory(), claudeUsageAttemptFileName)
	if attempt, err := os.Stat(attemptPath); err == nil && usage.Now.Sub(attempt.ModTime()) < claudeUsageRefreshSpanSeconds*time.Second {
		return false
	}
	if _, loggedIn := usage.accessToken(); !loggedIn {
		return false
	}
	if err := os.MkdirAll(usage.cacheDirectory(), privateDirectoryMode); err != nil {
		return false
	}
	if err := os.WriteFile(attemptPath, nil, privateFileMode); err != nil {
		return false
	}
	return os.Chtimes(attemptPath, usage.Now, usage.Now) == nil
}

func (usage ClaudeUsage) Refresh(ctx context.Context, client *http.Client) error {
	token, loggedIn := usage.accessToken()
	if !loggedIn {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, claudeUsageTimeoutSeconds*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeUsageURL, http.NoBody)
	if err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("anthropic-beta", claudeUsageBeta)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", claudeUsageUserAgent)

	followingNoRedirect := *client
	followingNoRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer followingNoRedirect.CloseIdleConnections()
	response, err := followingNoRedirect.Do(request)
	if err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("claude usage: the usage endpoint answered %d", response.StatusCode)
	}
	answer, err := io.ReadAll(io.LimitReader(response.Body, claudeUsageMaxAnswerBytes+1))
	if err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	if len(answer) > claudeUsageMaxAnswerBytes || !json.Valid(answer) {
		return fmt.Errorf("claude usage: the usage endpoint answered no JSON of at most %d bytes", claudeUsageMaxAnswerBytes)
	}
	return usage.writeCache(claudeScopedWindows(answer))
}

func (usage ClaudeUsage) writeCache(windows []ScopedWindow) error {
	content, err := json.Marshal(claudeUsageCache{FetchedAtUnixSeconds: usage.unixSeconds(), WeeklyScoped: windows})
	if err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	if err := os.MkdirAll(usage.cacheDirectory(), privateDirectoryMode); err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	cachePath := filepath.Join(usage.cacheDirectory(), claudeUsageCacheFileName)
	partialPath := cachePath + "." + strconv.Itoa(os.Getpid()) + ".partial"
	if err := os.WriteFile(partialPath, content, privateFileMode); err != nil {
		return fmt.Errorf("claude usage: %w", err)
	}
	if err := os.Rename(partialPath, cachePath); err != nil {
		_ = os.Remove(partialPath)
		return fmt.Errorf("claude usage: %w", err)
	}
	return nil
}

func claudeScopedWindows(answer []byte) []ScopedWindow {
	limits, _ := object(answer)["limits"].([]any)
	var windows []ScopedWindow
	for _, entry := range limits {
		limit, _ := entry.(map[string]any)
		percent := number(limit, "percent")
		if kind, _ := limit["kind"].(string); kind != claudeUsageScopedKind || percent == nil {
			continue
		}
		text, _ := limit["resets_at"].(string)
		windows = appendScopedWindow(windows, printable(section(section(limit, "scope"), "model"), "display_name"), percent, text)
	}
	return windows
}

func appendScopedWindow(windows []ScopedWindow, label string, usedPercentage *float64, resetsAt string) []ScopedWindow {
	if label == "" || len(windows) >= claudeUsageMaxScopedWindows {
		return windows
	}
	if runes := []rune(label); len(runes) > claudeUsageMaxLabelRunes {
		label = strings.TrimSpace(string(runes[:claudeUsageMaxLabelRunes]))
	}
	return append(windows, ScopedWindow{Label: label, UsedPercentage: usedPercentage, ResetsAt: instantAsUTC(resetsAt)})
}

func instantAsUTC(text string) string {
	instant, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || instant.Unix() < 0 || instant.Unix() > lastRFC3339UnixSeconds {
		return ""
	}
	return instant.UTC().Format(time.RFC3339)
}

func (usage ClaudeUsage) accessToken() (string, bool) {
	configDir := usage.Machine.Getenv(harness.ClaudeCode.SpawnEnvVar)
	if configDir == "" {
		return "", false
	}
	content, readable := readBounded(filepath.Join(fromHome(usage.Machine, configDir), claudeCredentialsFileName), claudeUsageMaxCredentialsBytes)
	if !readable {
		return "", false
	}
	oauth := section(object(content), "claudeAiOauth")
	token, _ := oauth["accessToken"].(string)
	if token == "" || strings.ContainsFunc(token, isNoTokenCharacter) {
		return "", false
	}
	if expiresAtMilliseconds := number(oauth, "expiresAt"); expiresAtMilliseconds != nil && *expiresAtMilliseconds/1000 <= usage.unixSeconds() {
		return "", false
	}
	return token, true
}

func isNoTokenCharacter(character rune) bool {
	return character > unicode.MaxASCII || !unicode.IsGraphic(character) || unicode.IsSpace(character)
}

func (usage ClaudeUsage) unixSeconds() float64 {
	return float64(usage.Now.UnixMilli()) / 1000
}

func (usage ClaudeUsage) cacheDirectory() string {
	if cacheHome := usage.Machine.Getenv(cacheHomeVariable); cacheHome != "" {
		return filepath.Join(cacheHome, cacheDirectoryName)
	}
	return filepath.Join(usage.Machine.HomeDirectory, ".cache", cacheDirectoryName)
}

func fromHome(machine Machine, path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return filepath.Join(machine.HomeDirectory, path[1:])
	}
	return path
}

func readBounded(path string, maxBytes int64) ([]byte, bool) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || int64(len(content)) > maxBytes {
		return nil, false
	}
	return content, true
}
