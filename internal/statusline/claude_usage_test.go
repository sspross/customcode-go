package statusline_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/outbound/outboundtest"
	"github.com/sspross/customcode-go/internal/statusline"
)

const (
	plantedAccessToken = "tok-only-the-usage-endpoint-may-see"
	usageHost          = "api.anthropic.com"
	usageOfTwoModels   = `{"limits": [
  {"kind": "session", "percent": 12, "resets_at": "2026-12-04T18:00:00+00:00"},
  {"kind": "weekly", "percent": 30, "resets_at": "2026-12-10T15:00:00+00:00"},
  {"kind": "weekly_scoped", "percent": 9, "resets_at": "2026-12-10T16:00:00.123456+01:00", "scope": {"model": {"display_name": " Fable "}}},
  {"kind": "weekly_scoped", "percent": 41.5, "scope": {"model": {"display_name": "Opus"}}}
]}`
)

var usageClock = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

type usageRequest struct {
	method string
	url    string
	header http.Header
}

type usageEndpoint struct {
	status   int
	body     string
	requests []usageRequest
}

func (endpoint *usageEndpoint) client(t *testing.T) *http.Client {
	t.Helper()
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		t.Fatal(err)
	}
	return outboundtest.Client(gate, outboundtest.Hosts{usageHost: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		endpoint.requests = append(endpoint.requests, usageRequest{method: request.Method, url: request.URL.String(), header: request.Header.Clone()})
		if endpoint.status != 0 {
			writer.WriteHeader(endpoint.status)
		}
		_, _ = io.WriteString(writer, endpoint.body)
	})})
}

type usageMachine struct {
	home      string
	configDir string
	cacheDir  string
}

func machineWithALogin(t *testing.T, credentials string) usageMachine {
	t.Helper()
	machine := machineWithoutALogin(t)
	if err := os.WriteFile(filepath.Join(machine.configDir, ".credentials.json"), []byte(credentials), 0o600); err != nil {
		t.Fatal(err)
	}
	return machine
}

func machineWithoutALogin(t *testing.T) usageMachine {
	t.Helper()
	home := t.TempDir()
	machine := usageMachine{home: home, configDir: filepath.Join(home, ".customcode", "claude"), cacheDir: filepath.Join(home, ".customcode", "outpost")}
	for _, directory := range []string{machine.configDir, machine.cacheDir} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return machine
}

func (machine usageMachine) at(now time.Time) statusline.ClaudeUsage {
	variables := map[string]string{"CLAUDE_CONFIG_DIR": machine.configDir}
	return statusline.ClaudeUsage{
		Machine: statusline.Machine{Getenv: func(name string) string { return variables[name] }, HomeDirectory: machine.home},
		Now:     now,
	}
}

func (machine usageMachine) plantCache(t *testing.T, content string) {
	t.Helper()
	if err := os.MkdirAll(machine.cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(machine.cacheDir, "claude-usage.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func loginOf(token string) string {
	return `{"claudeAiOauth": {"accessToken": "` + token + `"}}`
}

func expectWindows(t *testing.T, got []statusline.ScopedWindow, want string) {
	t.Helper()
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != want {
		t.Errorf("windows %s, want %s", encoded, want)
	}
}

func TestARefreshAsksTheUsageEndpointWithTheLoginAndKeepsTheModelScopedWeeklyLimits(t *testing.T) {
	machine := machineWithALogin(t, loginOf(plantedAccessToken))
	endpoint := &usageEndpoint{body: usageOfTwoModels}

	if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
		t.Fatal(err)
	}

	if len(endpoint.requests) != 1 {
		t.Fatalf("%d requests, want one", len(endpoint.requests))
	}
	request := endpoint.requests[0]
	if request.method != http.MethodGet || request.url != "https://api.anthropic.com/api/oauth/usage" {
		t.Errorf("request %s %s", request.method, request.url)
	}
	for name, want := range map[string]string{
		"Authorization":  "Bearer " + plantedAccessToken,
		"Anthropic-Beta": "oauth-2025-04-20",
		"Accept":         "application/json",
		"User-Agent":     "customcode-statusline",
	} {
		if got := request.header.Get(name); got != want {
			t.Errorf("header %s is %q, want %q", name, got, want)
		}
	}
	expectWindows(t, machine.at(usageClock.Add(time.Minute)).CachedWeeklyScopedLimits(),
		`[{"label":"Fable","used_percentage":9,"resets_at":"2026-12-10T15:00:00Z"},{"label":"Opus","used_percentage":41.5}]`)
}

func TestTheCacheHoldsTheLimitNumbersAndNothingOfTheLogin(t *testing.T) {
	machine := machineWithALogin(t, loginOf(plantedAccessToken))
	endpoint := &usageEndpoint{body: usageOfTwoModels}
	if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(machine.cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "claude-usage.json" {
		t.Fatalf("cache directory holds %v, want only claude-usage.json", entries)
	}
	content, err := os.ReadFile(filepath.Join(machine.cacheDir, "claude-usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"fetched_at":1796385600,"weekly_scoped":[{"label":"Fable","used_percentage":9,"resets_at":"2026-12-10T15:00:00Z"},{"label":"Opus","used_percentage":41.5}]}`
	if string(content) != want {
		t.Errorf("cache %s, want %s", content, want)
	}
	if info, err := os.Stat(filepath.Join(machine.cacheDir, "claude-usage.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("cache file mode %v, %v; want 0600", info.Mode().Perm(), err)
	}
}

func TestARefreshKeepsOnlyWellFormedModelScopedWeeklyLimits(t *testing.T) {
	answers := map[string]string{
		`[]`:              `null`,
		`{"limits": {}}`:  `null`,
		`{"limits": [7]}`: `null`,
		`{"limits": [{"kind": "weekly", "percent": 9, "scope": {"model": {"display_name": "Fable"}}}]}`:                                             `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": "  "}}}]}`:                                         `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": 7}}}]}`:                                            `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9}]}`:                                                                                     `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": "9", "scope": {"model": {"display_name": "Fable"}}}]}`:                                    `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": true, "scope": {"model": {"display_name": "Fable"}}}]}`:                                   `null`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "resets_at": "2026-12-10T15:00:00", "scope": {"model": {"display_name": "Fable"}}}]}`:  `[{"label":"Fable","used_percentage":9}]`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "resets_at": 1796385600, "scope": {"model": {"display_name": "Fable"}}}]}`:             `[{"label":"Fable","used_percentage":9}]`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 0, "resets_at": "2026-12-10T15:00:00Z", "scope": {"model": {"display_name": "Fable"}}}]}`: `[{"label":"Fable","used_percentage":0,"resets_at":"2026-12-10T15:00:00Z"}]`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": "` + strings.Repeat("é", 60) + `"}}}]}`:            `[{"label":"` + strings.Repeat("é", 40) + `","used_percentage":9}]`,
		`{"limits": [{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": "Fa\u001b[31mble"}}}]}`:                            `[{"label":"Fa[31mble","used_percentage":9}]`,
	}
	for answer, want := range answers {
		t.Run(answer, func(t *testing.T) {
			machine := machineWithALogin(t, loginOf(plantedAccessToken))
			endpoint := &usageEndpoint{body: answer}
			if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
				t.Fatal(err)
			}
			expectWindows(t, machine.at(usageClock).CachedWeeklyScopedLimits(), want)
		})
	}
}

func TestARefreshKeepsAtMostFourModelScopedWeeklyLimits(t *testing.T) {
	limit := `{"kind": "weekly_scoped", "percent": 9, "scope": {"model": {"display_name": "Fable"}}}`
	machine := machineWithALogin(t, loginOf(plantedAccessToken))
	endpoint := &usageEndpoint{body: `{"limits": [` + strings.Join([]string{limit, limit, limit, limit, limit, limit}, ",") + `]}`}

	if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
		t.Fatal(err)
	}

	if got := len(machine.at(usageClock).CachedWeeklyScopedLimits()); got != 4 {
		t.Errorf("%d windows, want 4", got)
	}
}

func TestARefreshWithoutAUsableLoginAsksNobody(t *testing.T) {
	expired := usageClock.Add(-time.Second).UnixMilli()
	logins := map[string]func(t *testing.T) usageMachine{
		"no login file":      machineWithoutALogin,
		"a file of no JSON":  func(t *testing.T) usageMachine { return machineWithALogin(t, "not json") },
		"a JSON list":        func(t *testing.T) usageMachine { return machineWithALogin(t, `[]`) },
		"no OAuth section":   func(t *testing.T) usageMachine { return machineWithALogin(t, `{}`) },
		"an empty token":     func(t *testing.T) usageMachine { return machineWithALogin(t, loginOf("")) },
		"a token of no text": func(t *testing.T) usageMachine { return machineWithALogin(t, `{"claudeAiOauth": {"accessToken": 7}}`) },
		"a token of two lines": func(t *testing.T) usageMachine {
			return machineWithALogin(t, `{"claudeAiOauth": {"accessToken": "tok\r\nX-Other: 1"}}`)
		},
		"an expired token": func(t *testing.T) usageMachine {
			return machineWithALogin(t, `{"claudeAiOauth": {"accessToken": "`+plantedAccessToken+`", "expiresAt": `+jsonNumber(expired)+`}}`)
		},
	}
	for name, plant := range logins {
		t.Run(name, func(t *testing.T) {
			machine := plant(t)
			endpoint := &usageEndpoint{body: usageOfTwoModels}

			_ = machine.at(usageClock).Refresh(context.Background(), endpoint.client(t))

			if len(endpoint.requests) != 0 {
				t.Errorf("%d requests, want none", len(endpoint.requests))
			}
			if machine.at(usageClock).ClaimRefresh() {
				t.Error("a refresh was claimed without a usable login")
			}
			if entries, err := os.ReadDir(machine.cacheDir); err != nil || len(entries) != 0 {
				t.Errorf("the Outpost's directory holds %v without a usable login, %v", entries, err)
			}
		})
	}
}

func jsonNumber(value int64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestARefreshUsesALoginThatHasNotExpiredYet(t *testing.T) {
	stillValid := usageClock.Add(time.Hour).UnixMilli()
	machine := machineWithALogin(t, `{"claudeAiOauth": {"accessToken": "`+plantedAccessToken+`", "expiresAt": `+jsonNumber(stillValid)+`}}`)
	endpoint := &usageEndpoint{body: usageOfTwoModels}

	if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
		t.Fatal(err)
	}

	if len(endpoint.requests) != 1 {
		t.Errorf("%d requests, want one", len(endpoint.requests))
	}
}

func TestARefreshNeverWritesToTheLogin(t *testing.T) {
	credentials := loginOf(plantedAccessToken)
	machine := machineWithALogin(t, credentials)
	endpoint := &usageEndpoint{body: usageOfTwoModels}

	if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(machine.configDir, ".credentials.json"))
	if err != nil || string(content) != credentials {
		t.Errorf("login file is %q, %v", content, err)
	}
}

func TestAnAnswerThatIsNoUsageLeavesTheCacheAsItWas(t *testing.T) {
	kept := `{"fetched_at":1796385000,"weekly_scoped":[{"label":"Fable","used_percentage":9}]}`
	endpoints := map[string]*usageEndpoint{
		"unauthorized":      {status: http.StatusUnauthorized, body: `{"limits": []}`},
		"a redirect":        {status: http.StatusFound, body: usageOfTwoModels},
		"a server error":    {status: http.StatusBadGateway, body: usageOfTwoModels},
		"a body of no JSON": {body: "<html>"},
	}
	for name, endpoint := range endpoints {
		t.Run(name, func(t *testing.T) {
			machine := machineWithALogin(t, loginOf(plantedAccessToken))
			machine.plantCache(t, kept)

			if err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t)); err == nil {
				t.Error("the refresh reports no failure")
			}

			content, err := os.ReadFile(filepath.Join(machine.cacheDir, "claude-usage.json"))
			if err != nil || string(content) != kept {
				t.Errorf("cache is %q, %v; want it untouched", content, err)
			}
		})
	}
}

func TestAFailedRefreshNamesNoLogin(t *testing.T) {
	machine := machineWithALogin(t, loginOf(plantedAccessToken))
	endpoint := &usageEndpoint{status: http.StatusUnauthorized, body: `{"error": "` + plantedAccessToken + `"}`}

	err := machine.at(usageClock).Refresh(context.Background(), endpoint.client(t))

	if err == nil || strings.Contains(err.Error(), plantedAccessToken) {
		t.Errorf("failure %v", err)
	}
}

func TestACachedLimitIsReportedForHalfAnHourAndNoLonger(t *testing.T) {
	machine := machineWithoutALogin(t)
	machine.plantCache(t, `{"fetched_at":1796385600,"weekly_scoped":[{"label":"Fable","used_percentage":9}]}`)

	expectWindows(t, machine.at(usageClock.Add(1800*time.Second)).CachedWeeklyScopedLimits(), `[{"label":"Fable","used_percentage":9}]`)
	expectWindows(t, machine.at(usageClock.Add(1801*time.Second)).CachedWeeklyScopedLimits(), `null`)
}

func TestACacheThatIsNoCacheReportsNothing(t *testing.T) {
	caches := map[string]string{
		"no JSON":              `<html>`,
		"a list":               `[]`,
		"no fetch time":        `{"weekly_scoped":[{"label":"Fable","used_percentage":9}]}`,
		"a fetch time of text": `{"fetched_at":"1796385600","weekly_scoped":[{"label":"Fable","used_percentage":9}]}`,
		"windows of no list":   `{"fetched_at":1796385600,"weekly_scoped":{"label":"Fable"}}`,
		"a window of no label": `{"fetched_at":1796385600,"weekly_scoped":[{"used_percentage":9}]}`,
		"a window of text":     `{"fetched_at":1796385600,"weekly_scoped":["Fable"]}`,
	}
	for name, cache := range caches {
		t.Run(name, func(t *testing.T) {
			machine := machineWithoutALogin(t)
			machine.plantCache(t, cache)
			expectWindows(t, machine.at(usageClock).CachedWeeklyScopedLimits(), `null`)
		})
	}
	t.Run("no file", func(t *testing.T) {
		expectWindows(t, machineWithoutALogin(t).at(usageClock).CachedWeeklyScopedLimits(), `null`)
	})
}

func TestACacheEditedByHandIsReportedOnlyInTheShapeTheIngestTakes(t *testing.T) {
	machine := machineWithoutALogin(t)
	machine.plantCache(t, `{"fetched_at":1796385600.5,"weekly_scoped":[`+
		`{"label":"`+strings.Repeat("l", 60)+`","used_percentage":9,"resets_at":"next week"},`+
		`{"label":"a","used_percentage":"9"},{"label":"b"},{"label":"c"},{"label":"d"},{"label":"e"}]}`)

	expectWindows(t, machine.at(usageClock).CachedWeeklyScopedLimits(),
		`[{"label":"`+strings.Repeat("l", 40)+`","used_percentage":9},{"label":"a"},{"label":"b"},{"label":"c"}]`)
}

func TestARefreshIsClaimedOncePerFiveMinutes(t *testing.T) {
	machine := machineWithALogin(t, loginOf(plantedAccessToken))

	if !machine.at(usageClock).ClaimRefresh() {
		t.Fatal("the first refresh is not claimed")
	}
	if machine.at(usageClock.Add(299 * time.Second)).ClaimRefresh() {
		t.Error("a second refresh is claimed within five minutes")
	}
	if !machine.at(usageClock.Add(300 * time.Second)).ClaimRefresh() {
		t.Error("no refresh is claimed after five minutes")
	}
	if machine.at(usageClock.Add(301 * time.Second)).ClaimRefresh() {
		t.Error("the claim after five minutes did not start a new span")
	}
}

func TestAClaimLeavesAnEmptyAttemptFileAndNothingOfTheLogin(t *testing.T) {
	machine := machineWithALogin(t, loginOf(plantedAccessToken))

	machine.at(usageClock).ClaimRefresh()

	content, err := os.ReadFile(filepath.Join(machine.cacheDir, "claude-usage.attempt"))
	if err != nil || len(content) != 0 {
		t.Errorf("attempt file is %q, %v; want an empty file", content, err)
	}
}

func TestTheUsageClientOfTheOutpostRefusesEveryHostOffTheOutboundList(t *testing.T) {
	client, err := statusline.ClaudeUsageClient()
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://customcode.example.com/api/oauth/usage", nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := client.Do(request)

	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Errorf("request to a host off the list: %v, want %v", err, outbound.ErrHostNotListed)
	}
}

func TestTheUsageEndpointIsOnTheOutboundListOfTheOutpost(t *testing.T) {
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		t.Fatal(err)
	}
	if err := gate.Check(statusline.ClaudeUsageHost + ":443"); err != nil {
		t.Error(err)
	}
	server, err := outbound.NewGate(outbound.Server)
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Check(statusline.ClaudeUsageHost + ":443"); !errors.Is(err, outbound.ErrHostNotListed) {
		t.Errorf("the server reaches the usage endpoint: %v", err)
	}
}

func TestARefreshFollowsNoRedirectEvenToAnotherListedHost(t *testing.T) {
	const otherListedHost = "update.code.visualstudio.com"
	machine := machineWithALogin(t, loginOf(plantedAccessToken))
	gate, err := outbound.NewGate(outbound.Outpost)
	if err != nil {
		t.Fatal(err)
	}
	followed := 0
	client := outboundtest.Client(gate, outboundtest.Hosts{
		usageHost: http.RedirectHandler("https://"+otherListedHost+"/api/oauth/usage", http.StatusFound),
		otherListedHost: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			followed++
			_, _ = io.WriteString(writer, usageOfTwoModels)
		}),
	})

	if err := machine.at(usageClock).Refresh(context.Background(), client); err == nil {
		t.Error("the refresh reports no failure")
	}

	if followed != 0 {
		t.Errorf("the refresh followed the redirect %d times", followed)
	}
	expectWindows(t, machine.at(usageClock).CachedWeeklyScopedLimits(), `null`)
}
