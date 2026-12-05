package statusline

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	ServerURLVariable     = "CUSTOMCODE_URL"
	TerminalTokenVariable = "CUSTOMCODE_TERMINAL_ID"
	TerminalHeader        = "X-Customcode-Terminal"
	IngestPath            = "/api/telemetry"
	MaxReportBytes        = 16 << 10
	sendTimeoutSeconds    = 3
	maxAnswerBytes        = 4 << 10
)

type Destination struct {
	serverURL     string
	terminalToken string
}

func DestinationOf(getenv func(string) string, enrolledEndpoints []string) (Destination, bool) {
	destination := Destination{serverURL: getenv(ServerURLVariable), terminalToken: getenv(TerminalTokenVariable)}
	if destination.serverURL == "" || destination.terminalToken == "" {
		return destination, false
	}
	return destination, slices.ContainsFunc(enrolledEndpoints, func(endpoint string) bool {
		return withoutLastSlashes(endpoint) == withoutLastSlashes(destination.serverURL)
	})
}

func withoutLastSlashes(serverURL string) string {
	return strings.TrimRight(serverURL, "/")
}

func (destination Destination) Send(ctx context.Context, report []byte) error {
	gate, err := outbound.NewGate(outbound.Outpost, destination.serverURL)
	if err != nil {
		return fmt.Errorf("statusline: %w", err)
	}
	client := gate.HTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(ctx, sendTimeoutSeconds*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, withoutLastSlashes(destination.serverURL)+IngestPath, bytes.NewReader(report))
	if err != nil {
		return fmt.Errorf("statusline: %w", err)
	}
	request.Header.Set(TerminalHeader, destination.terminalToken)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("statusline: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxAnswerBytes))
	return nil
}
