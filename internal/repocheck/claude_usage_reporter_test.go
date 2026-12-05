package repocheck_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const reportWithTheCachedLimit = `{"agent":"claude","model":"claude-opus-4-7","effort":"high","context":{"used_percentage":42.9,"total_input_tokens":85800},` +
	`"rate_limits":{"weekly_scoped":[{"label":"Fable","used_percentage":9,"resets_at":"2026-12-10T15:00:00Z"}]}}`

func TestTheSeededClaudeStatusLineReportsTheModelScopedLimitCachedOnTheMachine(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	cacheDirectory := filepath.Join(home, ".customcode", "outpost")
	cache := `{"fetched_at":` + strconv.FormatInt(time.Now().Unix(), 10) +
		`,"weekly_scoped":[{"label":"Fable","used_percentage":9,"resets_at":"2026-12-10T15:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(cacheDirectory, "claude-usage.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	requests := make(chan telemetryRequest, 4)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		requests <- telemetryRequest{method: request.Method, path: request.URL.Path, header: request.Header.Clone(), body: string(body)}
		writer.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(server.Close)
	enrollTheOutpostAt(t, home, server.URL)

	result, _ := runInTerminal(t, home, seededStatusLineCommand(t, "claude"), reportingPayload,
		"CUSTOMCODE_URL="+server.URL, "CUSTOMCODE_TERMINAL_ID=deadbeef", "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".customcode", "claude"))

	if result.exitCode != 0 || result.stdout != markedLine || result.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want 0, %q and no stderr", result.exitCode, result.stdout, result.stderr, markedLine)
	}
	select {
	case request := <-requests:
		if request.body != reportWithTheCachedLimit {
			t.Errorf("report %s, want %s", request.body, reportWithTheCachedLimit)
		}
	case <-time.After(statuslineReportDeadlineSeconds * time.Second):
		t.Fatal("the server received no report")
	}
	if _, err := os.Stat(filepath.Join(cacheDirectory, "claude-usage.attempt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a usage refresh was claimed on a Machine without a Claude Code login: %v", err)
	}
}
