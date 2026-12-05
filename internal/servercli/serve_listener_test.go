package servercli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/servercli"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/waittest"
)

const waitSeconds = 10

var (
	slowRouteEntered = make(chan struct{}, 1)
	slowRouteRelease = make(chan struct{})
	listeningLine    = regexp.MustCompile(`(?m)^listening on (\S+), URL (\S+)$`)
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("/api/test/private", account.RequireSession(dependencies.Store,
			http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusNoContent)
			})))
		routes.HandleFunc("POST /test/write", func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNoContent)
		})
		routes.HandleFunc("GET /test/slow", func(writer http.ResponseWriter, _ *http.Request) {
			slowRouteEntered <- struct{}{}
			<-slowRouteRelease
			_, _ = writer.Write([]byte("finished"))
		})
	})
}

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(written []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(written)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}

type runningServer struct {
	boundAddress string
	url          string
	stop         context.CancelFunc
	exitCode     chan int
	stdout       *lockedBuffer
	stderr       *lockedBuffer
}

func startServer(t *testing.T, args ...string) runningServer {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	stdout, stderr := &lockedBuffer{}, &lockedBuffer{}
	running := runningServer{stop: stop, exitCode: make(chan int, 1), stdout: stdout, stderr: stderr}
	go func() { running.exitCode <- servercli.Serve(ctx, args, stdout, stderr) }()
	t.Cleanup(stop)
	listening := waittest.HoldsWithin(waitSeconds*time.Second, func() bool {
		if match := listeningLine.FindStringSubmatch(stdout.String()); match != nil {
			running.boundAddress, running.url = match[1], match[2]
			return true
		}
		select {
		case exitCode := <-running.exitCode:
			t.Fatalf("serve exited with %d before listening, stderr = %q", exitCode, stderr.String())
		default:
		}
		return false
	})
	if listening {
		return running
	}
	t.Fatalf("serve did not report its listener, stdout = %q, stderr = %q", stdout.String(), stderr.String())
	return running
}

func withoutNetworkSettings(t *testing.T) string {
	t.Helper()
	t.Setenv("CUSTOMCODE_LISTEN", "")
	t.Setenv("CUSTOMCODE_PORT", "")
	t.Setenv("CUSTOMCODE_URL", "")
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	return filepath.Join(t.TempDir(), "data")
}

func postStatus(t *testing.T, running runningServer, origin string) int {
	t.Helper()
	request, err := http.NewRequest("POST", "http://"+running.boundAddress+"/test/write", http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	request.Header.Set("Origin", origin)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func assertPostStatuses(t *testing.T, running runningServer, wantByOrigin map[string]int) {
	t.Helper()
	for origin, want := range wantByOrigin {
		if got := postStatus(t, running, origin); got != want {
			t.Errorf("POST with Origin %s: status = %d; want %d", origin, got, want)
		}
	}
}

func TestServeWithNoSettingsOffersLoopbackAndPort8000(t *testing.T) {
	withoutNetworkSettings(t)

	exitCode, _, stderr := runServer(t, "serve", "--help")

	if exitCode != 2 {
		t.Fatalf("exit code = %d; want 2", exitCode)
	}
	for _, want := range []string{
		"address to bind; anything other than loopback opens the server to the network (CUSTOMCODE_LISTEN) (default \"127.0.0.1\")",
		"port to bind (CUSTOMCODE_PORT) (default \"8000\")",
		"unset means the stored one, else http://localhost:<port> (CUSTOMCODE_URL)",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("usage lacks %q:\n%s", want, stderr)
		}
	}
}

func TestServeWithNoListenSettingBindsLoopbackOnlyAndAnswersTheHealthCheck(t *testing.T) {
	dataDir := withoutNetworkSettings(t)

	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	host, port, err := net.SplitHostPort(running.boundAddress)
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("bound address = %q (%v); want host 127.0.0.1", running.boundAddress, err)
	}
	if want := "http://localhost:" + port; running.url != want {
		t.Fatalf("URL = %q; want %q", running.url, want)
	}
	response, err := http.Get("http://" + running.boundAddress + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != 200 || string(body) != "ok\n" {
		t.Fatalf("status = %d, body = %q; want 200 and %q", response.StatusCode, body, "ok\n")
	}
	assertPostStatuses(t, running, map[string]int{
		"http://localhost:" + port: 204,
		"http://127.0.0.1:" + port: 204,
		"https://foreign.example":  403,
	})
}

func TestServeBindsTheListenSettingFromTheEnvironment(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	t.Setenv("CUSTOMCODE_LISTEN", "0.0.0.0")
	t.Setenv("CUSTOMCODE_PORT", "0")

	running := startServer(t, "--data-dir", dataDir)

	host, _, err := net.SplitHostPort(running.boundAddress)
	if bound := net.ParseIP(host); err != nil || bound == nil || !bound.IsUnspecified() {
		t.Fatalf("bound address = %q (%v); want every interface", running.boundAddress, err)
	}
}

func TestServeTakesTheURLFromTheStoreAndTheEnvironmentWinsOverIt(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := opened.SetSetting(context.Background(), store.SettingURL, "https://stored.example"); err != nil {
		t.Fatalf("store the URL: %v", err)
	}
	if err := opened.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	fromStore := startServer(t, "--data-dir", dataDir, "--port", "0")
	if fromStore.url != "https://stored.example" {
		t.Fatalf("URL = %q; want the stored https://stored.example", fromStore.url)
	}
	assertPostStatuses(t, fromStore, map[string]int{
		"https://stored.example":         204,
		"https://customcode.example.com": 403,
	})
	fromStore.stop()
	<-fromStore.exitCode

	t.Setenv("CUSTOMCODE_URL", "https://customcode.example.com/")
	fromEnvironment := startServer(t, "--data-dir", dataDir, "--port", "0")
	if fromEnvironment.url != "https://customcode.example.com" {
		t.Fatalf("URL = %q; want https://customcode.example.com from the environment", fromEnvironment.url)
	}
	assertPostStatuses(t, fromEnvironment, map[string]int{
		"https://customcode.example.com": 204,
		"https://stored.example":         403,
	})
}

func TestServeRefusesUnusableNetworkSettings(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--port", "http"}, "customcode serve: port \"http\": want a number from 0 to 65535\n"},
		{[]string{"--port", "65536"}, "customcode serve: port \"65536\": want a number from 0 to 65535\n"},
		{[]string{"--port", "0", "--url", "customcode.example.com"},
			"customcode serve: URL \"customcode.example.com\": want http:// or https:// followed by a host and nothing after it\n"},
	}
	for _, testCase := range cases {
		dataDir := withoutNetworkSettings(t)
		var stdout, stderr bytes.Buffer

		exitCode := servercli.Serve(context.Background(), append([]string{"--data-dir", dataDir}, testCase.args...), &stdout, &stderr)

		if exitCode != 2 || stderr.String() != testCase.want {
			t.Errorf("%v: exit code = %d, stderr = %q; want 2 and %q", testCase.args, exitCode, stderr.String(), testCase.want)
		}
	}
}

func TestServeFinishesARunningRequestBeforeItStops(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")
	type result struct {
		body string
		err  error
	}
	answered := make(chan result, 1)
	go func() {
		response, err := http.Get("http://" + running.boundAddress + "/test/slow")
		if err != nil {
			answered <- result{err: err}
			return
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		answered <- result{body: string(body), err: err}
	}()
	<-slowRouteEntered

	running.stop()
	select {
	case exitCode := <-running.exitCode:
		t.Fatalf("serve exited with %d while a request was still running", exitCode)
	case <-time.After(100 * time.Millisecond):
	}
	close(slowRouteRelease)

	if got := <-answered; got.err != nil || got.body != "finished" {
		t.Fatalf("running request: body = %q, error = %v; want %q", got.body, got.err, "finished")
	}
	if exitCode := <-running.exitCode; exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, running.stderr.String())
	}
	if connection, err := net.DialTimeout("tcp", running.boundAddress, time.Second); err == nil {
		_ = connection.Close()
		t.Fatal("the stopped server still accepts connections")
	}
}

func enrollAt(t *testing.T, running runningServer, enrollToken string) (endpoints []string) {
	t.Helper()
	response, err := http.Post("http://"+running.boundAddress+"/api/outpost/enroll", "application/json",
		strings.NewReader(`{"token":"`+enrollToken+`","hostname":"vm.example"}`))
	if err != nil {
		t.Fatalf("POST the enroll exchange: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	var enrolled struct {
		Endpoints []string `json:"endpoints"`
	}
	if err := json.NewDecoder(response.Body).Decode(&enrolled); err != nil || response.StatusCode != 201 {
		t.Fatalf("enroll exchange: status = %d, decode error = %v", response.StatusCode, err)
	}
	return enrolled.Endpoints
}

func mintEnrollToken(t *testing.T, dataDir string) string {
	t.Helper()
	exitCode, stdout, stderr := runServer(t, "enroll-command", "--data-dir", dataDir, "--name", "vm")
	words := strings.Fields(stdout)
	if exitCode != 0 || len(words) < 3 || words[len(words)-3] != "enroll" {
		t.Fatalf("enroll-command: exit code = %d, stdout = %q, stderr = %q", exitCode, stdout, stderr)
	}
	return words[len(words)-1]
}

func TestServeHandsOutpostsTheURLUnlessASeparateOutpostEndpointIsSet(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	t.Setenv("CUSTOMCODE_URL", "https://customcode.example.com")
	t.Setenv("CUSTOMCODE_OUTPOST_URL", "")

	sharingTheURL := startServer(t, "--data-dir", dataDir, "--port", "0")
	if endpoints := enrollAt(t, sharingTheURL, mintEnrollToken(t, dataDir)); !slices.Equal(endpoints, []string{"https://customcode.example.com"}) {
		t.Fatalf("endpoints = %v; want the URL setting alone", endpoints)
	}
	sharingTheURL.stop()
	<-sharingTheURL.exitCode

	t.Setenv("CUSTOMCODE_OUTPOST_URL", "https://outposts.example:8443/")
	separate := startServer(t, "--data-dir", dataDir, "--port", "0")
	if endpoints := enrollAt(t, separate, mintEnrollToken(t, dataDir)); !slices.Equal(endpoints, []string{"https://outposts.example:8443"}) {
		t.Fatalf("endpoints = %v; want the separate Outpost endpoint alone", endpoints)
	}
	if separate.url != "https://customcode.example.com" {
		t.Fatalf("URL = %q; want it untouched by the Outpost endpoint", separate.url)
	}
}

func TestServeRefusesAnUnusableOutpostEndpoint(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	var stdout, stderr bytes.Buffer

	exitCode := servercli.Serve(context.Background(), []string{"--data-dir", dataDir, "--port", "0", "--outpost-url", "outposts.example"}, &stdout, &stderr)

	want := "customcode serve: separate Outpost endpoint: URL \"outposts.example\": want http:// or https:// followed by a host and nothing after it\n"
	if exitCode != 2 || stderr.String() != want {
		t.Fatalf("exit code = %d, stderr = %q; want 2 and %q", exitCode, stderr.String(), want)
	}
}
