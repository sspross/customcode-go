package telemetry_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/telemetry"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	terminalID   = 7
	token        = "token-of-terminal-seven"
	fullReport   = `{"model":"claude-opus-4-8","effort":"high","context":{"used_percentage":42.5,"total_input_tokens":85000},"rate_limits":{"five_hour":{"used_percentage":12,"resets_at":"2026-07-10T18:00:00Z"},"seven_day":{"used_percentage":63,"resets_at":"2026-07-14T00:00:00Z"}}}`
	foreignShape = `{"agent":"codex","model":"gpt-5.1-codex","tokens":{"input":1234},"windows":[{"used_percent":42.5}]}`
)

type reporting struct {
	t       *testing.T
	server  apitest.Server
	tokens  *terminaltoken.Index
	cookies []*http.Cookie
}

func newReporting(t *testing.T) reporting {
	t.Helper()
	tokens := terminaltoken.NewIndex()
	server := apitest.NewServerWith(t, func(dependencies *httpserver.Dependencies) { dependencies.TerminalTokens = tokens })
	return reporting{t: t, server: server, tokens: tokens, cookies: server.LogIn(t)}
}

func (r reporting) report(givenToken, body string) int {
	r.t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, telemetry.Path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if givenToken != "" {
		request.Header.Set(terminaltoken.Header, givenToken)
	}
	recorder := httptest.NewRecorder()
	r.server.Handler.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusAccepted && recorder.Body.Len() != 0 {
		r.t.Fatalf("an accepted report answered the body %q; want none", recorder.Body.String())
	}
	return recorder.Code
}

func (r reporting) accept(body string) {
	r.t.Helper()
	if status := r.report(token, body); status != http.StatusAccepted {
		r.t.Fatalf("the report %s answered %d; want 202", body, status)
	}
}

func (r reporting) polled() map[string]map[string]any {
	r.t.Helper()
	answer := r.server.Get(statuspoll.Path, r.cookies...)
	if answer.Status != http.StatusOK {
		r.t.Fatalf("the status poll answered %d %s", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(r.t, http.MethodGet, statuspoll.Path, answer)
	var status struct {
		Terminals map[string]map[string]any `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		r.t.Fatal(err)
	}
	return status.Terminals
}

func (r reporting) slot(agent string) map[string]any {
	r.t.Helper()
	slots, reported := r.polled()[strconv.Itoa(terminalID)]
	if !reported {
		r.t.Fatalf("the poll carries no Telemetry of Terminal %d", terminalID)
	}
	slot, isObject := slots[agent].(map[string]any)
	if !isObject {
		r.t.Fatalf("the poll's slots are %v; want the %s slot filled", slots, agent)
	}
	return slot
}

func TestAReportReachesThePollInTheSlotOfClaudeCode(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	telemetry.UseClock(r.tokens, func() time.Time { return time.Date(2026, 7, 10, 14, 0, 0, 0, time.UTC) })

	r.accept(fullReport)

	want := map[string]any{
		"model":  "claude-opus-4-8",
		"effort": "high",
		"context": map[string]any{
			"used_percentage": 42.5, "total_input_tokens": 85000.0,
		},
		"rate_limits": map[string]any{
			"five_hour": map[string]any{"used_percentage": 12.0, "resets_at": "2026-07-10T18:00:00Z"},
			"seven_day": map[string]any{"used_percentage": 63.0, "resets_at": "2026-07-14T00:00:00Z"},
		},
		"last_seen_at": "2026-07-10T14:00:00Z",
	}
	if got := r.slot("claude"); !reflect.DeepEqual(got, want) {
		t.Fatalf("the claude slot is\n%v\nwant\n%v", got, want)
	}
	if slots := r.polled()[strconv.Itoa(terminalID)]; slots["antigravity"] != nil {
		t.Fatalf("the antigravity slot is %v; want it empty", slots["antigravity"])
	}
}

func TestAnAntigravityReportFillsItsOwnSlotWithTheContextWindow(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)

	r.accept(`{"agent":"antigravity","context":{"used_percentage":0,"total_input_tokens":0,"window_tokens":1048576},"config_hash":"abc123"}`)

	slot := r.slot("antigravity")
	wantContext := map[string]any{"used_percentage": 0.0, "total_input_tokens": 0.0, "window_tokens": 1048576.0}
	if !reflect.DeepEqual(slot["context"], wantContext) {
		t.Fatalf("the context is %v; want %v", slot["context"], wantContext)
	}
	if slot["config_hash"] != "abc123" {
		t.Fatalf("the config hash is %v; want abc123", slot["config_hash"])
	}
	if slots := r.polled()[strconv.Itoa(terminalID)]; slots["claude"] != nil {
		t.Fatalf("the claude slot is %v; want it empty", slots["claude"])
	}
}

func TestTheLatestReportWinsAndTakesTheSlotOfItsAgent(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)

	r.accept(`{"model":"claude-sonnet-5"}`)
	r.accept(`{"agent":"antigravity","model":"gemini-3-pro"}`)

	if model := r.slot("antigravity")["model"]; model != "gemini-3-pro" {
		t.Fatalf("the model is %v; want gemini-3-pro", model)
	}
	if slots := r.polled()[strconv.Itoa(terminalID)]; slots["claude"] != nil {
		t.Fatalf("the claude slot is %v; want it empty after Antigravity reported", slots["claude"])
	}
}

func TestAnEmptyReportIsAHeartbeat(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)

	r.accept(`{}`)

	slot := r.slot("claude")
	for _, field := range []string{"model", "effort", "context", "rate_limits"} {
		if value, present := slot[field]; !present || value != nil {
			t.Errorf("%s is %v (present %t); want null", field, value, present)
		}
	}
	if slot["last_seen_at"] == nil {
		t.Error("the heartbeat carries no last_seen_at")
	}
}

func TestAnUnknownFieldIsIgnored(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)

	r.accept(`{"model":"claude-opus-4-8","cost_usd":1.234,"context":{"cached":3}}`)

	slot := r.slot("claude")
	if _, carried := slot["cost_usd"]; carried || slot["model"] != "claude-opus-4-8" {
		t.Fatalf("the slot is %v; want the model and no cost_usd", slot)
	}
}

func TestModelScopedWeeklyLimitsAreCappedInCountAndLabelLength(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	windows := make([]string, 0, 9)
	for index := range 9 {
		windows = append(windows, `{"label":"`+strings.Repeat("é", 41)+strconv.Itoa(index)+`","used_percentage":9,"resets_at":"2026-11-26T15:00:00Z"}`)
	}

	r.accept(`{"rate_limits":{"weekly_scoped":[` + strings.Join(windows, ",") + `]}}`)

	limits, _ := r.slot("claude")["rate_limits"].(map[string]any)
	scoped, _ := limits["weekly_scoped"].([]any)
	if len(scoped) != 8 {
		t.Fatalf("the poll carries %d model-scoped limits; want 8", len(scoped))
	}
	want := map[string]any{"label": strings.Repeat("é", 40), "used_percentage": 9.0, "resets_at": "2026-11-26T15:00:00Z"}
	if !reflect.DeepEqual(scoped[0], want) {
		t.Fatalf("the first model-scoped limit is %v; want %v", scoped[0], want)
	}
}

func TestAnUnknownOrRetiredTokenIsNotFound(t *testing.T) {
	r := newReporting(t)
	if status := r.report("never-registered", fullReport); status != http.StatusNotFound {
		t.Fatalf("a never registered token answered %d; want 404", status)
	}
	r.tokens.Register(terminalID, "old")
	r.tokens.Register(terminalID, "new")
	if status := r.report("old", fullReport); status != http.StatusNotFound {
		t.Fatalf("the retired token answered %d; want 404", status)
	}
	if status := r.report("new", fullReport); status != http.StatusAccepted {
		t.Fatalf("the current token answered %d; want 202", status)
	}
}

func TestAReportTheContractDoesNotAllowIsUnprocessable(t *testing.T) {
	cases := map[string]string{
		"a Harness without a reporter":      `{"agent":"codex"}`,
		"Pi":                                `{"agent":"pi"}`,
		"opencode":                          `{"agent":"opencode"}`,
		"an unknown agent":                  `{"agent":"cursor"}`,
		"an agent that is null":             `{"agent":null}`,
		"another reporter's shape":          foreignShape,
		"a model that is no string":         `{"model":5}`,
		"a percentage that is no number":    `{"context":{"used_percentage":"half"}}`,
		"a token count that is no integer":  `{"context":{"total_input_tokens":1.5}}`,
		"a reset time that is no timestamp": `{"rate_limits":{"five_hour":{"resets_at":"tomorrow"}}}`,
		"a model-scoped limit with no name": `{"rate_limits":{"weekly_scoped":[{"used_percentage":9}]}}`,
		"a body that is no object":          `[]`,
		"a body that is no JSON":            `model=opus`,
		"an empty body":                     ``,
		"two documents":                     `{} {}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newReporting(t)
			r.tokens.Register(terminalID, token)
			if status := r.report(token, body); status != http.StatusUnprocessableEntity {
				t.Fatalf("the report %s answered %d; want 422", body, status)
			}
			if _, reported := r.polled()[strconv.Itoa(terminalID)]; reported {
				t.Fatal("the refused report reached the poll")
			}
		})
	}
}

func TestAReportWithoutTheTokenHeaderIsUnprocessable(t *testing.T) {
	r := newReporting(t)
	if status := r.report("", fullReport); status != http.StatusUnprocessableEntity {
		t.Fatalf("a report without the header answered %d; want 422", status)
	}
}

func TestAReportNeedsNoSession(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, telemetry.Path, strings.NewReader(`{}`))
	request.Header.Set(terminaltoken.Header, token)
	recorder := httptest.NewRecorder()
	r.server.Handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("a report without a session and without a content type answered %d; want 202", recorder.Code)
	}
}

func TestATerminalThatNeverReportedIsAbsentFromThePoll(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	if terminals := r.polled(); len(terminals) != 0 {
		t.Fatalf("the poll carries %v; want no Terminal", terminals)
	}
}

func TestARespawnClearsTheSnapshot(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	r.accept(fullReport)

	r.tokens.Register(terminalID, token)

	if terminals := r.polled(); len(terminals) != 0 {
		t.Fatalf("the poll carries %v after the respawn; want no Terminal", terminals)
	}
}

func TestAReconnectKeepsTheSnapshot(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	r.accept(fullReport)

	r.tokens.Adopt(terminalID, token)

	if model := r.slot("claude")["model"]; model != "claude-opus-4-8" {
		t.Fatalf("the model after the reconnect is %v; want claude-opus-4-8", model)
	}
}

func TestADeletedTerminalLosesItsSnapshot(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	r.accept(fullReport)

	r.tokens.Unregister(terminalID)

	if terminals := r.polled(); len(terminals) != 0 {
		t.Fatalf("the poll carries %v after the delete; want no Terminal", terminals)
	}
}

func TestEveryHarnessWithAReporterIsAcceptedAndEveryOtherRefused(t *testing.T) {
	for _, each := range harness.All() {
		r := newReporting(t)
		r.tokens.Register(terminalID, token)
		want := http.StatusUnprocessableEntity
		if each.HasTelemetryReporter {
			want = http.StatusAccepted
		}
		if status := r.report(token, `{"agent":"`+each.Key+`"}`); status != want {
			t.Errorf("a report of %s answered %d; want %d", each.Key, status, want)
		}
		if each.HasTelemetryReporter {
			r.slot(each.Key)
		}
	}
}
