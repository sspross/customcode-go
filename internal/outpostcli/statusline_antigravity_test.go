package outpostcli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostcli"
)

const (
	accountEmail       = "someone@customcode.example.com"
	reportingServerURL = "https://customcode.example.com"
	terminalToken      = "deadbeef"
	markedAgyLine      = "\x1b[38;5;40m◧\x1b[0m · Gemini 4 Argon (Medium) · 1% · app\n"
	unmarkedAgyLine    = "Gemini 4 Argon (Medium) · 1% · app\n"
	agyPayload         = `{
  "cwd": "/srv/app",
  "session_id": "0b0c",
  "email": "someone@customcode.example.com",
  "account": {"email": "someone@customcode.example.com"},
  "model": {"id": "Gemini 4 Argon (Medium)", "display_name": "Gemini 4 Argon", "effort": "medium"},
  "version": "1.5.11",
  "workspace": {"current_dir": "/srv/app", "project_dir": "/srv/app"},
  "context_window": {
    "total_input_tokens": 13732,
    "total_output_tokens": 5,
    "context_window_size": 1048576,
    "used_percentage": 1.31,
    "remaining_percentage": 98.69
  },
  "quota": {
    "3p-5h": {"remaining_fraction": 0.25, "reset_time": "2026-11-18T12:34:53Z", "reset_in_seconds": 17981},
    "3p-weekly": {"remaining_fraction": 1, "reset_time": "2026-11-25T07:34:53Z", "reset_in_seconds": 604781},
    "gemini-5h": {"remaining_fraction": 1, "reset_time": "2026-11-18T13:00:00Z", "reset_in_seconds": 17981},
    "gemini-argon-wtu-weekly": {"remaining_fraction": 0.9, "reset_time": "2026-11-25T07:33:30Z", "reset_in_seconds": 604698},
    "gemini-weekly": {"remaining_fraction": 1, "reset_time": "2026-11-25T07:34:53Z", "reset_in_seconds": 604781}
  },
  "agent_state": "idle",
  "plan_tier": "pro"
}`
)

func agyPayloadWith(t *testing.T, overrides map[string]any) string {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(agyPayload), &payload); err != nil {
		t.Fatal(err)
	}
	for name, value := range overrides {
		payload[name] = value
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func agyPayloadWithRaw(t *testing.T, name, rawValue string) string {
	t.Helper()
	return agyPayloadWith(t, map[string]any{name: json.RawMessage(rawValue)})
}

type agyStartedSender struct {
	harnessKey string
	report     []byte
}

type reporterRun struct {
	statuslineRun
	starts []agyStartedSender
}

func insideATerminal() map[string]string {
	return map[string]string{"CUSTOMCODE_URL": reportingServerURL, "CUSTOMCODE_TERMINAL_ID": terminalToken}
}

func runReporter(home, payload string, environment map[string]string) reporterRun {
	return runReporterStarting(home, strings.NewReader(payload), environment, nil, "--harness", "antigravity")
}

func runReporterStarting(home string, stdin io.Reader, environment map[string]string, startError error, args ...string) reporterRun {
	var run reporterRun
	var stdout, stderr bytes.Buffer
	command := outpostcli.StatuslineCommand(outpostcli.StatuslineProcess{
		Stdin:         stdin,
		HomeDirectory: func() (string, error) { return home, nil },
		Getenv:        func(name string) string { return environment[name] },
		StartSender: func(harnessKey string, report []byte) error {
			run.starts = append(run.starts, agyStartedSender{harnessKey: harnessKey, report: report})
			return startError
		},
		EnrolledEndpoints: func() []string { return []string{environment["CUSTOMCODE_URL"]} },
	})
	run.exitCode = command.Run(args, &stdout, &stderr)
	run.stdout, run.stderr = stdout.String(), stderr.String()
	return run
}

func reportedBody(t *testing.T, run reporterRun) map[string]any {
	t.Helper()
	if len(run.starts) != 1 {
		t.Fatalf("the reporter started %d detached processes; want one report", len(run.starts))
	}
	var body map[string]any
	if err := json.Unmarshal(run.starts[0].report, &body); err != nil {
		t.Fatalf("the report %q is not one JSON object: %v", run.starts[0].report, err)
	}
	return body
}

func bodyOf(t *testing.T, payload string) map[string]any {
	t.Helper()
	return reportedBody(t, runReporter(t.TempDir(), payload, insideATerminal()))
}

func expectBody(t *testing.T, got map[string]any, wantJSON string) {
	t.Helper()
	var want map[string]any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the report is\n%v\nwant\n%v", got, want)
	}
}

func expectPart(t *testing.T, body map[string]any, name, wantJSON string) {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(body[name], want) {
		t.Errorf("%s is %v; want %v", name, body[name], want)
	}
}

func TestAnAgyPayloadIsReportedAsModelEffortContextAndTheTightestWindows(t *testing.T) {
	run := runReporter(t.TempDir(), agyPayload, insideATerminal())

	expectLine(t, run.statuslineRun, markedAgyLine)
	expectBody(t, reportedBody(t, run), `{
		"agent": "antigravity",
		"model": "Gemini 4 Argon (Medium)",
		"effort": "medium",
		"context": {"used_percentage": 1.31, "total_input_tokens": 13732, "window_tokens": 1048576},
		"rate_limits": {
			"five_hour": {"used_percentage": 75, "resets_at": "2026-11-18T12:34:53Z"},
			"seven_day": {"used_percentage": 10, "resets_at": "2026-11-25T07:33:30Z"}
		}
	}`)
}

func TestTokenCountsAreReportedAsJSONIntegers(t *testing.T) {
	payload := agyPayloadWithRaw(t, "context_window", `{"total_input_tokens": 85000.0, "context_window_size": 2.0e5, "used_percentage": 42.5}`)

	run := runReporter(t.TempDir(), payload, insideATerminal())

	reportedBody(t, run)
	sent := string(run.starts[0].report)
	for _, want := range []string{`"total_input_tokens":85000,`, `"window_tokens":200000}`} {
		if !strings.Contains(sent, want) {
			t.Errorf("the report %s does not carry %s", sent, want)
		}
	}
}

func TestEachSlotTakesTheTightestWindowOfItsPeriod(t *testing.T) {
	body := bodyOf(t, agyPayloadWithRaw(t, "quota", `{
		"3p-5h": {"remaining_fraction": 1, "reset_time": "2026-11-18T12:00:00Z"},
		"gemini-5h": {"remaining_fraction": 0.4, "reset_time": "2026-11-18T13:00:00.123456789Z"},
		"3p-weekly": {"remaining_fraction": 0.02, "reset_time": "2026-11-25T07:00:00Z"},
		"gemini-weekly": {"remaining_fraction": 1},
		"gemini-monthly": {"remaining_fraction": 0},
		"5h-something-else": {"remaining_fraction": 0}
	}`))

	expectPart(t, body, "rate_limits", `{
		"five_hour": {"used_percentage": 60, "resets_at": "2026-11-18T13:00:00Z"},
		"seven_day": {"used_percentage": 98, "resets_at": "2026-11-25T07:00:00Z"}
	}`)
}

func TestAWindowsUseIsClampedAndRoundedToTwoDecimals(t *testing.T) {
	body := bodyOf(t, agyPayloadWithRaw(t, "quota", `{
		"gemini-5h": {"remaining_fraction": 0.666666},
		"3p-5h": {"remaining_fraction": 0.9},
		"gemini-weekly": {"remaining_fraction": -0.5},
		"3p-weekly": {"remaining_fraction": 0.3}
	}`))

	expectPart(t, body, "rate_limits", `{"five_hour": {"used_percentage": 33.33}, "seven_day": {"used_percentage": 100}}`)

	body = bodyOf(t, agyPayloadWithRaw(t, "quota", `{"gemini-5h": {"remaining_fraction": 1.5}}`))

	expectPart(t, body, "rate_limits", `{"five_hour": {"used_percentage": 0}}`)
}

func TestAResetTimeKeepsItsOffsetAndATimeWithoutOneIsTakenAsUTC(t *testing.T) {
	body := bodyOf(t, agyPayloadWithRaw(t, "quota", `{
		"gemini-5h": {"remaining_fraction": 0.5, "reset_time": "2026-11-18T15:00:00.5+02:00"},
		"gemini-weekly": {"remaining_fraction": 0.5, "reset_time": "2026-11-25T07:00:00"}
	}`))

	expectPart(t, body, "rate_limits", `{
		"five_hour": {"used_percentage": 50, "resets_at": "2026-11-18T15:00:00+02:00"},
		"seven_day": {"used_percentage": 50, "resets_at": "2026-11-25T07:00:00Z"}
	}`)
}

func TestAWindowWithABrokenResetTimeStillReportsItsUse(t *testing.T) {
	for _, resetTime := range []string{`"next tuesday"`, `1795000000`, `null`, `""`, `"2026-13-45T99:00:00Z"`} {
		t.Run(resetTime, func(t *testing.T) {
			body := bodyOf(t, agyPayloadWithRaw(t, "quota", `{"gemini-weekly": {"remaining_fraction": 0.5, "reset_time": `+resetTime+`}}`))

			expectPart(t, body, "rate_limits", `{"seven_day": {"used_percentage": 50}}`)
		})
	}
}

func TestTheAccountEmailNeverLeavesTheMachine(t *testing.T) {
	run := runReporter(t.TempDir(), agyPayload, insideATerminal())

	body := reportedBody(t, run)
	if strings.Contains(string(run.starts[0].report), accountEmail) {
		t.Errorf("the account email is in the report: %s", run.starts[0].report)
	}
	if strings.Contains(run.stdout, accountEmail) {
		t.Errorf("the account email is in the printed line %q", run.stdout)
	}
	var fields []string
	for name := range body {
		fields = append(fields, name)
	}
	if len(fields) != 5 || body["agent"] != "antigravity" || body["model"] == nil || body["effort"] == nil || body["context"] == nil || body["rate_limits"] == nil {
		t.Errorf("the report carries the fields %v; want agent, model, effort, context and rate_limits only", fields)
	}
}

func TestNoFieldOutsideTheAllowlistIsReportedWhereverThePayloadPutsIt(t *testing.T) {
	const secret = "not-for-the-server"
	payload := `{
		"cwd": "/srv/app", "secret": "` + secret + `", "config_hash": "` + secret + `", "agent": "` + secret + `",
		"model": {"id": "Gemini", "effort": "low", "secret": "` + secret + `", "account": "` + secret + `"},
		"context_window": {"used_percentage": 2, "secret": "` + secret + `", "current_usage": {"note": "` + secret + `"}},
		"quota": {"gemini-5h": {"remaining_fraction": 0.5, "secret": "` + secret + `", "label": "` + secret + `"}, "` + secret + `-weekly": {"remaining_fraction": 0.5}},
		"rate_limits": {"weekly_scoped": [{"label": "` + secret + `"}]}
	}`

	run := runReporter(t.TempDir(), payload, insideATerminal())

	expectBody(t, reportedBody(t, run), `{
		"agent": "antigravity", "model": "Gemini", "effort": "low", "context": {"used_percentage": 2},
		"rate_limits": {"five_hour": {"used_percentage": 50}, "seven_day": {"used_percentage": 50}}
	}`)
}

func TestTheReportBodyCarriesNeitherTheTerminalTokenNorTheServerURL(t *testing.T) {
	run := runReporter(t.TempDir(), agyPayload, insideATerminal())

	reportedBody(t, run)
	if sent := string(run.starts[0].report); strings.Contains(sent, terminalToken) || strings.Contains(sent, reportingServerURL) {
		t.Errorf("the report body %s carries the Terminal token or the server URL", sent)
	}
	if run.starts[0].harnessKey != "antigravity" {
		t.Errorf("the sender is started for %q; want antigravity", run.starts[0].harnessKey)
	}
}

func TestTheReportCarriesTheHashOfTheAppliedConfigDir(t *testing.T) {
	home := t.TempDir()
	applied := filepath.Join(home, strings.TrimPrefix(harness.Antigravity.ConfigDirTargetTilde, "~/"))
	if err := os.MkdirAll(applied, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(applied, "hash"), []byte("abc1234\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	body := reportedBody(t, runReporter(home, agyPayload, insideATerminal()))

	if body["config_hash"] != "abc1234" {
		t.Errorf("config_hash is %v; want abc1234", body["config_hash"])
	}
}

func TestAnEmptyOrOversizedHashFileIsNotReported(t *testing.T) {
	for name, content := range map[string]string{"empty": " \n", "oversized": strings.Repeat("a", 5000), "not a hash": "abc/../1234"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			applied := filepath.Join(home, ".customcode", "antigravity")
			if err := os.MkdirAll(applied, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(applied, "hash"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			body := reportedBody(t, runReporter(home, agyPayload, insideATerminal()))

			if _, reported := body["config_hash"]; reported {
				t.Errorf("config_hash is %v; want none", body["config_hash"])
			}
		})
	}
}

func TestASignedOutAgyReportsAHeartbeatWithNoMeters(t *testing.T) {
	signedOut := `{
		"cwd": "/srv/app", "model": null, "version": "1.5.11",
		"context_window": {"total_input_tokens": 0, "total_output_tokens": 0, "context_window_size": 0, "used_percentage": 0, "remaining_percentage": 0, "current_usage": null},
		"agent_state": "authenticating"
	}`

	run := runReporter(t.TempDir(), signedOut, insideATerminal())

	expectLine(t, run.statuslineRun, "\x1b[38;5;40m◧\x1b[0m · 0% · app\n")
	expectBody(t, reportedBody(t, run), `{"agent": "antigravity"}`)
}

func TestAFreshSessionAlreadyReportsItsContextWindow(t *testing.T) {
	body := bodyOf(t, agyPayloadWithRaw(t, "context_window",
		`{"total_input_tokens": 0, "total_output_tokens": 0, "context_window_size": 1048576, "used_percentage": 0, "remaining_percentage": 100}`))

	expectPart(t, body, "context", `{"used_percentage": 0, "total_input_tokens": 0, "window_tokens": 1048576}`)
}

func TestAWindowSizeThatIsNoPositiveNumberIsNotReported(t *testing.T) {
	for _, size := range []string{`-1`, `"1048576"`, `null`, `true`, `1e300`} {
		t.Run(size, func(t *testing.T) {
			body := bodyOf(t, agyPayloadWithRaw(t, "context_window",
				`{"total_input_tokens": 13732, "context_window_size": `+size+`, "used_percentage": 1.31}`))

			expectPart(t, body, "context", `{"used_percentage": 1.31, "total_input_tokens": 13732}`)
		})
	}
}

func TestAPayloadWithoutQuotaReportsNoLimits(t *testing.T) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(agyPayload), &payload); err != nil {
		t.Fatal(err)
	}
	delete(payload, "quota")
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}

	body := bodyOf(t, string(encoded))

	if _, reported := body["rate_limits"]; reported || body["model"] != "Gemini 4 Argon (Medium)" {
		t.Errorf("the report is %v; want the model and no rate_limits", body)
	}
}

func brokenAgyPayloads(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"malformed":            "not json at all",
		"not an object":        "[1, 2]",
		"non-finite numbers":   `{"context_window": {"used_percentage": NaN, "total_input_tokens": Infinity}, "quota": {"x-5h": {"remaining_fraction": NaN}}}`,
		"numbers out of range": `{"context_window": {"used_percentage": 1e999, "total_input_tokens": 1e999}}`,
		"huge numbers":         `{"cwd": "/srv/app", "context_window": {"used_percentage": 1e300, "total_input_tokens": 1e300, "context_window_size": 1e300}, "quota": {"x-5h": {"remaining_fraction": -1e300}, "x-weekly": {"remaining_fraction": 1e300}}}`,
		"empty":                `{}`,
		"signed out":           `{"cwd": "/srv/app", "model": null, "context_window": {"used_percentage": 0, "current_usage": null}, "agent_state": "authenticating"}`,
		"empty quota":          agyPayloadWithRaw(t, "quota", `{}`),
		"null quota":           agyPayloadWithRaw(t, "quota", `null`),
		"quota a list":         agyPayloadWithRaw(t, "quota", `["3p-5h"]`),
		"unknown and broken windows": agyPayloadWithRaw(t, "quota", `{
			"mystery": {"remaining_fraction": 0.5},
			"gemini-5h": "soon",
			"3p-5h": {"remaining_fraction": "half"},
			"3p-weekly": {"remaining_fraction": true},
			"gemini-weekly": {"remaining_fraction": 0.5, "reset_time": "next tuesday"}
		}`),
		"wrong types":       agyPayloadWith(t, map[string]any{"model": "gemini", "context_window": 7}),
		"wrong nesting":     `{"model": {"id": 4, "effort": ["high"]}, "context_window": {"used_percentage": "1", "total_input_tokens": {}, "context_window_size": []}, "quota": 3}`,
		"fractional tokens": `{"context_window": {"total_input_tokens": 12.9, "context_window_size": 100.5, "used_percentage": -3}}`,
	}
}

func TestEveryPayloadStillPrintsALineAndStartsOneReport(t *testing.T) {
	for name, payload := range brokenAgyPayloads(t) {
		t.Run(name, func(t *testing.T) {
			run := runReporter(t.TempDir(), payload, insideATerminal())

			if run.exitCode != 0 || run.stderr != "" || !strings.HasSuffix(run.stdout, "\n") || strings.Count(run.stdout, "\n") != 1 {
				t.Errorf("exit code %d, stdout %q, stderr %q; want 0, one line and no stderr", run.exitCode, run.stdout, run.stderr)
			}
			if body := reportedBody(t, run); body["agent"] != "antigravity" {
				t.Errorf("the report is %v; want it to name the agent", body)
			}
		})
	}
}

func TestUnknownAndBrokenWindowsLeaveTheReadableOnes(t *testing.T) {
	body := bodyOf(t, brokenAgyPayloads(t)["unknown and broken windows"])

	expectPart(t, body, "rate_limits", `{"seven_day": {"used_percentage": 50}}`)
}

func TestTheLineIsPrintedWhenTheReportCannotBeStarted(t *testing.T) {
	run := runReporterStarting(t.TempDir(), strings.NewReader(agyPayload), insideATerminal(),
		errors.New("fork: resource temporarily unavailable"), "--harness", "antigravity")

	expectLine(t, run.statuslineRun, markedAgyLine)
}

func TestNothingIsReportedAndTheMarkIsDroppedOutsideAReportingTerminal(t *testing.T) {
	environments := map[string]map[string]string{
		"outside customcode": {},
		"no Terminal token":  {"CUSTOMCODE_URL": reportingServerURL},
		"no server URL":      {"CUSTOMCODE_TERMINAL_ID": terminalToken},
	}
	for name, environment := range environments {
		t.Run(name, func(t *testing.T) {
			run := runReporter(t.TempDir(), agyPayload, environment)

			expectLine(t, run.statuslineRun, unmarkedAgyLine)
			if len(run.starts) != 0 {
				t.Errorf("the reporter started %d detached processes; want none", len(run.starts))
			}
		})
	}
}

type receivedReport struct {
	method  string
	path    string
	headers http.Header
	body    string
}

func ownServer(t *testing.T, status int) (*httptest.Server, *[]receivedReport) {
	t.Helper()
	var received []receivedReport
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		received = append(received, receivedReport{method: request.Method, path: request.URL.Path, headers: request.Header.Clone(), body: string(body)})
		writer.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server, &received
}

func runDetached(t *testing.T, start agyStartedSender, environment map[string]string) reporterRun {
	t.Helper()
	return runReporterStarting(t.TempDir(), bytes.NewReader(start.report), environment, nil, "--harness", start.harnessKey, "--send")
}

func TestTheDetachedReportPostsTheBodyToTheTerminalsOwnServer(t *testing.T) {
	server, received := ownServer(t, http.StatusAccepted)
	environment := map[string]string{"CUSTOMCODE_URL": server.URL + "/", "CUSTOMCODE_TERMINAL_ID": terminalToken}
	first := runReporter(t.TempDir(), agyPayload, environment)
	reportedBody(t, first)

	detached := runDetached(t, first.starts[0], environment)

	if detached.exitCode != 0 || detached.stdout != "" || detached.stderr != "" || len(detached.starts) != 0 {
		t.Errorf("the detached report: exit code %d, stdout %q, stderr %q, %d starts; want a silent exit 0", detached.exitCode, detached.stdout, detached.stderr, len(detached.starts))
	}
	if len(*received) != 1 {
		t.Fatalf("the server received %d requests; want one", len(*received))
	}
	report := (*received)[0]
	if report.method != http.MethodPost || report.path != "/api/telemetry" {
		t.Errorf("the request is %s %s; want POST /api/telemetry", report.method, report.path)
	}
	if report.headers.Get("X-Customcode-Terminal") != terminalToken || report.headers.Get("Content-Type") != "application/json" {
		t.Errorf("the headers are %v; want the Terminal token and a JSON content type", report.headers)
	}
	for _, unwanted := range []string{"Origin", "Cookie", "Authorization"} {
		if report.headers.Get(unwanted) != "" {
			t.Errorf("the request carries the header %s: %q", unwanted, report.headers.Get(unwanted))
		}
	}
	if report.body != string(first.starts[0].report) {
		t.Errorf("the posted body is %s; want %s", report.body, first.starts[0].report)
	}
}

func TestTheDetachedReportEndsQuietlyWhateverTheServerAnswers(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		server, received := ownServer(t, status)
		environment := map[string]string{"CUSTOMCODE_URL": server.URL, "CUSTOMCODE_TERMINAL_ID": terminalToken}
		first := runReporter(t.TempDir(), agyPayload, environment)

		detached := runDetached(t, first.starts[0], environment)

		if detached.exitCode != 0 || detached.stdout != "" || detached.stderr != "" || len(*received) != 1 {
			t.Errorf("answer %d: exit code %d, stdout %q, stderr %q, %d requests", status, detached.exitCode, detached.stdout, detached.stderr, len(*received))
		}
	}
}

func TestTheDetachedReportEndsQuietlyWhenTheServerCannotBeReached(t *testing.T) {
	server, _ := ownServer(t, http.StatusAccepted)
	environment := map[string]string{"CUSTOMCODE_URL": server.URL, "CUSTOMCODE_TERMINAL_ID": terminalToken}
	first := runReporter(t.TempDir(), agyPayload, environment)
	server.Close()

	detached := runDetached(t, first.starts[0], environment)

	if detached.exitCode != 0 || detached.stdout != "" || detached.stderr != "" {
		t.Errorf("exit code %d, stdout %q, stderr %q; want a silent exit 0", detached.exitCode, detached.stdout, detached.stderr)
	}
}

func TestTheDetachedReportFollowsNoRedirectAwayFromTheOwnServer(t *testing.T) {
	elsewhere, receivedElsewhere := ownServer(t, http.StatusAccepted)
	redirecting := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, elsewhere.URL+"/api/telemetry", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)
	environment := map[string]string{"CUSTOMCODE_URL": redirecting.URL, "CUSTOMCODE_TERMINAL_ID": terminalToken}
	first := runReporter(t.TempDir(), agyPayload, environment)

	detached := runDetached(t, first.starts[0], environment)

	if detached.exitCode != 0 || len(*receivedElsewhere) != 0 {
		t.Errorf("exit code %d, %d requests reached another host; want 0 and none", detached.exitCode, len(*receivedElsewhere))
	}
}

func TestTheDetachedReportPostsNothingOutsideAReportingTerminal(t *testing.T) {
	server, received := ownServer(t, http.StatusAccepted)
	inside := map[string]string{"CUSTOMCODE_URL": server.URL, "CUSTOMCODE_TERMINAL_ID": terminalToken}
	first := runReporter(t.TempDir(), agyPayload, inside)

	detached := runDetached(t, first.starts[0], map[string]string{"CUSTOMCODE_URL": server.URL})

	if detached.exitCode != 0 || len(*received) != 0 {
		t.Errorf("exit code %d, %d requests; want 0 and none without a Terminal token", detached.exitCode, len(*received))
	}
}
