package statusline_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/statusline"
)

type receivedReport struct {
	method string
	path   string
	header http.Header
	body   string
}

type ingest struct {
	server   *httptest.Server
	lock     sync.Mutex
	received []receivedReport
}

func startIngest(t *testing.T, answer http.HandlerFunc) *ingest {
	t.Helper()
	recording := &ingest{}
	recording.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		recording.lock.Lock()
		recording.received = append(recording.received, receivedReport{method: request.Method, path: request.URL.Path, header: request.Header.Clone(), body: string(body)})
		recording.lock.Unlock()
		answer(writer, request)
	}))
	t.Cleanup(recording.server.Close)
	return recording
}

func (recording *ingest) reports() []receivedReport {
	recording.lock.Lock()
	defer recording.lock.Unlock()
	return append([]receivedReport(nil), recording.received...)
}

func accepted(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusAccepted)
}

func destinationFrom(variables map[string]string) (statusline.Destination, bool) {
	return statusline.DestinationOf(func(name string) string { return variables[name] })
}

func TestThereIsADestinationOnlyWhileBothVariablesOfATerminalAreSet(t *testing.T) {
	cases := []struct {
		variables map[string]string
		reporting bool
	}{
		{map[string]string{"CUSTOMCODE_URL": "https://customcode.example.com", "CUSTOMCODE_TERMINAL_ID": "deadbeef"}, true},
		{map[string]string{"CUSTOMCODE_URL": "https://customcode.example.com"}, false},
		{map[string]string{"CUSTOMCODE_TERMINAL_ID": "deadbeef"}, false},
		{map[string]string{"CUSTOMCODE_URL": "", "CUSTOMCODE_TERMINAL_ID": ""}, false},
		{nil, false},
	}
	for _, testCase := range cases {
		if _, reporting := destinationFrom(testCase.variables); reporting != testCase.reporting {
			t.Errorf("variables %v: reporting = %v, want %v", testCase.variables, reporting, testCase.reporting)
		}
	}
}

func TestSendPostsTheReportToTheTelemetryIngestOfTheServerWithTheTerminalToken(t *testing.T) {
	for _, suffix := range []string{"", "/", "//"} {
		recording := startIngest(t, accepted)
		destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": recording.server.URL + suffix, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})

		if err := destination.Send(context.Background(), []byte(`{"agent":"claude"}`)); err != nil {
			t.Fatal(err)
		}

		reports := recording.reports()
		if len(reports) != 1 {
			t.Fatalf("the server received %d requests, want 1", len(reports))
		}
		got := reports[0]
		if got.method != http.MethodPost || got.path != "/api/telemetry" || got.body != `{"agent":"claude"}` {
			t.Errorf("request %s %s with body %q", got.method, got.path, got.body)
		}
		if got.header.Get("X-Customcode-Terminal") != "deadbeef" || got.header.Get("Content-Type") != "application/json" {
			t.Errorf("headers %v", got.header)
		}
		for _, absent := range []string{"Origin", "Cookie", "Authorization"} {
			if got.header.Get(absent) != "" {
				t.Errorf("the request carries the header %s: %q", absent, got.header.Get(absent))
			}
		}
	}
}

func TestSendIgnoresWhatTheServerAnswers(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		recording := startIngest(t, func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(status) })
		destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": recording.server.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})
		if err := destination.Send(context.Background(), []byte(`{}`)); err != nil {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestSendFollowsNoRedirectSoTheTokenReachesTheOwnServerOnly(t *testing.T) {
	elsewhere := startIngest(t, accepted)
	own := startIngest(t, func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, elsewhere.server.URL+"/api/telemetry", http.StatusTemporaryRedirect)
	})
	sameHost := startIngest(t, nil)
	sameHost.server.Config.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/moved" {
			t.Error("the redirect to another path of the own server was followed")
		}
		http.Redirect(writer, request, "/moved", http.StatusPermanentRedirect)
	})

	for _, server := range []*ingest{own, sameHost} {
		destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": server.server.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})
		_ = destination.Send(context.Background(), []byte(`{}`))
	}

	if reports := elsewhere.reports(); len(reports) != 0 {
		t.Errorf("a host the reporter was redirected to received %d requests", len(reports))
	}
}

func TestSendRefusesAServerURLTheOutboundGateCannotList(t *testing.T) {
	for _, serverURL := range []string{"ftp://customcode.example.com", "customcode.example.com", "https://", "://", "__ACTIVE_ENDPOINT__"} {
		destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": serverURL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})
		if err := destination.Send(context.Background(), []byte(`{}`)); err == nil {
			t.Errorf("server URL %q: Send reported no error", serverURL)
		}
	}
}

func TestSendFailsInsteadOfWaitingWhenNothingListens(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(accepted))
	closed.Close()
	destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": closed.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})
	if err := destination.Send(context.Background(), []byte(`{}`)); err == nil {
		t.Error("Send to a closed port reported no error")
	}
}

func TestSendGivesUpOnAServerThatDoesNotAnswerWithinThreeSeconds(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(hanging.Close)
	t.Cleanup(func() { close(release) })
	destination, _ := destinationFrom(map[string]string{"CUSTOMCODE_URL": hanging.URL, "CUSTOMCODE_TERMINAL_ID": "deadbeef"})

	started := time.Now()
	err := destination.Send(context.Background(), []byte(`{}`))
	waited := time.Since(started)

	if err == nil {
		t.Error("Send to a server that never answers reported no error")
	}
	if waited < 2500*time.Millisecond || waited > 5*time.Second {
		t.Errorf("Send gave up after %s, want about 3s", waited)
	}
}
