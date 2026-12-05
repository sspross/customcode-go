package telemetry_test

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/statusline"
	"github.com/sspross/customcode-go/internal/telemetry"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const claudeCodeStatusPayload = `{
  "cwd": "/srv/app",
  "model": {"id": "claude-opus-4-8", "display_name": "Opus 4.8"},
  "effort": {"level": "high"},
  "context_window": {"total_input_tokens": 85000, "used_percentage": 42.5, "context_window_size": 200000},
  "rate_limits": {
    "five_hour": {"used_percentage": 12.0, "resets_at": 1783706400},
    "seven_day": {"used_percentage": 63.0, "resets_at": 1783987200}
  },
  "cost": {"total_cost_usd": 1.23}
}`

func TestTheReporterNamesTheIngestTheWayTheServerDoes(t *testing.T) {
	if statusline.IngestPath != telemetry.Path {
		t.Errorf("the reporter posts to %q, the ingest is at %q", statusline.IngestPath, telemetry.Path)
	}
	if statusline.TerminalHeader != terminaltoken.Header {
		t.Errorf("the reporter sends the header %q, the server reads %q", statusline.TerminalHeader, terminaltoken.Header)
	}
	if statusline.TerminalTokenVariable != terminaltoken.EnvironmentVariable {
		t.Errorf("the reporter reads %q, a Terminal carries %q", statusline.TerminalTokenVariable, terminaltoken.EnvironmentVariable)
	}
	if statusline.MaxReportBytes > telemetry.MaxReportBytes {
		t.Errorf("the reporter sends up to %d bytes, the ingest reads %d", statusline.MaxReportBytes, telemetry.MaxReportBytes)
	}
}

func TestTheReportOfTheClaudeCodeReporterIsWhatTheIngestAcceptsAndThePollShows(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	listening := httptest.NewServer(r.server.Handler)
	t.Cleanup(listening.Close)
	variables := map[string]string{
		statusline.ServerURLVariable:     listening.URL + "/",
		statusline.TerminalTokenVariable: token,
	}
	getenv := func(name string) string { return variables[name] }
	nine := 9.0
	report := statusline.ClaudeReport([]byte(claudeCodeStatusPayload), statusline.Machine{Getenv: getenv},
		[]statusline.ScopedWindow{{Label: "Fable", UsedPercentage: &nine, ResetsAt: "2026-11-26T15:00:00Z"}})

	destination, reporting := statusline.DestinationOf(getenv, []string{listening.URL})
	if !reporting {
		t.Fatal("no destination from the variables of a Terminal")
	}
	if err := destination.Send(context.Background(), report); err != nil {
		t.Fatal(err)
	}

	slot := r.slot("claude")
	delete(slot, "last_seen_at")
	want := map[string]any{
		"model":  "claude-opus-4-8",
		"effort": "high",
		"context": map[string]any{
			"used_percentage": 42.5, "total_input_tokens": 85000.0,
		},
		"rate_limits": map[string]any{
			"five_hour": map[string]any{"used_percentage": 12.0, "resets_at": "2026-07-10T18:00:00Z"},
			"seven_day": map[string]any{"used_percentage": 63.0, "resets_at": "2026-07-14T00:00:00Z"},
			"weekly_scoped": []any{
				map[string]any{"label": "Fable", "used_percentage": 9.0, "resets_at": "2026-11-26T15:00:00Z"},
			},
		},
	}
	if !reflect.DeepEqual(slot, want) {
		t.Fatalf("the claude slot is\n%v\nwant\n%v", slot, want)
	}
}
