package telemetry

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	Path = "/api/telemetry"

	MaxReportBytes      = 64 * 1024
	MaxScopedWindows    = 8
	MaxScopedLabelRunes = 40
	missingTokenDetail  = "The " + terminaltoken.Header + " header is missing."
	invalidReportDetail = "The report is not a Telemetry report."
	unknownAgentDetail  = "This Agent has no Telemetry reporter."
	notFoundDetail      = "Not Found"
)

var errNotAReport = errors.New("not a Telemetry report")

type reportedAgent struct {
	Agent json.RawMessage `json:"agent"`
}

type namedWindows struct {
	RateLimits *struct {
		WeeklyScoped []struct {
			Label *string `json:"label"`
		} `json:"weekly_scoped"`
	} `json:"rate_limits"`
}

func defaultAgent() string {
	return harness.ClaudeCode.Key
}

func ingest(tokens *terminaltoken.Index, live *snapshots) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		token := request.Header.Get(terminaltoken.Header)
		if token == "" {
			httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, missingTokenDetail)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, MaxReportBytes))
		if err != nil {
			httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, invalidReportDetail)
			return
		}
		agent, hasReporter, err := agentOf(body)
		if err != nil {
			httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, invalidReportDetail)
			return
		}
		if !hasReporter {
			httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, unknownAgentDetail)
			return
		}
		telemetry, err := telemetryOf(body)
		if err != nil {
			httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, invalidReportDetail)
			return
		}
		terminalID, found := tokens.Resolve(token)
		if !found {
			httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
			return
		}
		live.record(terminalID, agent, telemetry)
		writer.WriteHeader(http.StatusAccepted)
	}
}

func agentOf(body []byte) (agent string, hasReporter bool, err error) {
	var reported reportedAgent
	if err := decodeOneObject(body, &reported); err != nil {
		return "", false, err
	}
	if reported.Agent == nil {
		return defaultAgent(), true, nil
	}
	if err := json.Unmarshal(reported.Agent, &agent); err != nil || bytes.Equal(reported.Agent, []byte("null")) {
		return "", false, nil
	}
	named, known := harness.ByKey(agent)
	return agent, known && named.HasTelemetryReporter, nil
}

func telemetryOf(body []byte) (api.TelemetryOut, error) {
	var report api.TelemetryIn
	if err := decodeOneObject(body, &report); err != nil {
		return api.TelemetryOut{}, err
	}
	var named namedWindows
	if err := decodeOneObject(body, &named); err != nil {
		return api.TelemetryOut{}, err
	}
	if named.RateLimits != nil {
		for _, window := range named.RateLimits.WeeklyScoped {
			if window.Label == nil {
				return api.TelemetryOut{}, errNotAReport
			}
		}
	}
	if report.RateLimits != nil {
		report.RateLimits.WeeklyScoped = capped(report.RateLimits.WeeklyScoped)
	}
	return api.TelemetryOut{
		Model:      report.Model,
		Effort:     report.Effort,
		Context:    report.Context,
		RateLimits: report.RateLimits,
		ConfigHash: report.ConfigHash,
	}, nil
}

func capped(windows []api.ScopedRateLimitWindowIn) []api.ScopedRateLimitWindowIn {
	if len(windows) > MaxScopedWindows {
		windows = windows[:MaxScopedWindows]
	}
	for index, window := range windows {
		if label := []rune(window.Label); len(label) > MaxScopedLabelRunes {
			windows[index].Label = string(label[:MaxScopedLabelRunes])
		}
	}
	return windows
}

func decodeOneObject(body []byte, into any) error {
	if trimmed := bytes.TrimSpace(body); len(trimmed) == 0 || trimmed[0] != '{' {
		return errNotAReport
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(into); err != nil {
		return errors.Join(errNotAReport, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errNotAReport
	}
	return nil
}
