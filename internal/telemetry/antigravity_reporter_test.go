package telemetry_test

import (
	"bytes"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/telemetry"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const agyStatusLinePayload = `{
  "cwd": "/srv/app",
  "account": {"email": "someone@customcode.example.com"},
  "model": {"id": "Gemini 4 Argon (Medium)", "display_name": "Gemini 4 Argon", "effort": "medium"},
  "context_window": {"total_input_tokens": 13732, "context_window_size": 1048576, "used_percentage": 1.31},
  "quota": {
    "3p-5h": {"remaining_fraction": 0.25, "reset_time": "2026-11-18T12:34:53Z"},
    "gemini-5h": {"remaining_fraction": 1, "reset_time": "2026-11-18T13:00:00Z"},
    "gemini-argon-wtu-weekly": {"remaining_fraction": 0.9, "reset_time": "2026-11-25T07:33:30.250Z"},
    "gemini-weekly": {"remaining_fraction": 1, "reset_time": "2026-11-25T07:34:53Z"}
  }
}`

func runAntigravityReporterAgainst(t *testing.T, r reporting, payload string) {
	t.Helper()
	listening := httptest.NewServer(r.server.Handler)
	t.Cleanup(listening.Close)
	environment := map[string]string{"CUSTOMCODE_URL": listening.URL, terminaltoken.EnvironmentVariable: token}
	var reports [][]byte
	run := func(stdin io.Reader, args ...string) {
		var stdout, stderr bytes.Buffer
		command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{
			Stdin:         stdin,
			HomeDirectory: func() (string, error) { return t.TempDir(), nil },
			Getenv:        func(name string) string { return environment[name] },
			StartSender: func(_ string, report []byte) error {
				reports = append(reports, report)
				return nil
			},
			EnrolledEndpoints: func() []string { return []string{listening.URL} },
		})
		if exitCode := command.Run(args, &stdout, &stderr); exitCode != 0 || stderr.Len() != 0 {
			t.Fatalf("outpost statusline %v: exit code %d, stderr %q", args, exitCode, stderr.String())
		}
	}
	run(strings.NewReader(payload), "--harness", "antigravity")
	if len(reports) != 1 {
		t.Fatalf("the reporter started %d senders; want one", len(reports))
	}
	run(bytes.NewReader(reports[0]), "--harness", "antigravity", "--send")
}

func TestAnAgyStatusLinePayloadLightsUpTheTerminalsMeters(t *testing.T) {
	r := newReporting(t)
	r.tokens.Register(terminalID, token)
	telemetry.UseClock(r.tokens, func() time.Time { return time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC) })

	runAntigravityReporterAgainst(t, r, agyStatusLinePayload)

	want := map[string]any{
		"model":  "Gemini 4 Argon (Medium)",
		"effort": "medium",
		"context": map[string]any{
			"used_percentage": 1.31, "total_input_tokens": 13732.0, "window_tokens": 1048576.0,
		},
		"rate_limits": map[string]any{
			"five_hour": map[string]any{"used_percentage": 75.0, "resets_at": "2026-11-18T12:34:53Z"},
			"seven_day": map[string]any{"used_percentage": 10.0, "resets_at": "2026-11-25T07:33:30Z"},
		},
		"last_seen_at": "2026-11-18T09:00:00Z",
	}
	if got := r.slot("antigravity"); !reflect.DeepEqual(got, want) {
		t.Fatalf("the antigravity slot is\n%v\nwant\n%v", got, want)
	}
}

func TestTheIngestAcceptsWhatTheAntigravityReporterSendsForAnyPayload(t *testing.T) {
	payloads := map[string]string{
		"malformed":          "not json at all",
		"not an object":      "[1, 2]",
		"non-finite numbers": `{"context_window": {"used_percentage": NaN, "total_input_tokens": Infinity}, "quota": {"x-5h": {"remaining_fraction": NaN}}}`,
		"huge numbers":       `{"context_window": {"used_percentage": 1e300, "total_input_tokens": 1e300, "context_window_size": 1e300}, "quota": {"x-5h": {"remaining_fraction": -1e300}, "x-weekly": {"remaining_fraction": 1e300}}}`,
		"negative numbers":   `{"context_window": {"used_percentage": -3, "total_input_tokens": -7, "context_window_size": -1}}`,
		"fractional tokens":  `{"context_window": {"total_input_tokens": 12.9, "context_window_size": 100.5}}`,
		"empty":              `{}`,
		"signed out":         `{"cwd": "/srv/app", "model": null, "context_window": {"used_percentage": 0, "context_window_size": 0, "current_usage": null}, "agent_state": "authenticating"}`,
		"null quota":         `{"model": {"id": "Gemini"}, "quota": null}`,
		"quota a list":       `{"model": {"id": "Gemini"}, "quota": ["3p-5h"]}`,
		"broken windows":     `{"quota": {"mystery": {"remaining_fraction": 0.5}, "gemini-5h": "soon", "3p-5h": {"remaining_fraction": "half"}, "3p-weekly": {"remaining_fraction": true}, "gemini-weekly": {"remaining_fraction": 0.5, "reset_time": "next tuesday"}}}`,
		"far reset times":    `{"quota": {"a-5h": {"remaining_fraction": 0.5, "reset_time": "0000-01-01T00:00:00Z"}, "a-weekly": {"remaining_fraction": 0.5, "reset_time": "9999-12-31T23:59:59+14:00"}}}`,
		"wrong types":        `{"model": "gemini", "context_window": 7, "quota": 3}`,
		"a very long model":  `{"model": {"id": "` + strings.Repeat("g", 100000) + `", "effort": "` + strings.Repeat("e", 100000) + `"}}`,
	}
	for name, payload := range payloads {
		t.Run(name, func(t *testing.T) {
			r := newReporting(t)
			r.tokens.Register(terminalID, token)

			runAntigravityReporterAgainst(t, r, payload)

			r.slot("antigravity")
		})
	}
}
