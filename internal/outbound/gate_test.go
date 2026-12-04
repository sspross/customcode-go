package outbound_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outbound"
)

const acceptWaitMilliseconds = 200

func newGate(t *testing.T, program outbound.Program, ownServerURLs ...string) *outbound.Gate {
	t.Helper()
	gate, err := outbound.NewGate(program, ownServerURLs...)
	if err != nil {
		t.Fatalf("NewGate(%q, %q): %v", program, ownServerURLs, err)
	}
	return gate
}

func listenerThatMustSeeNoConnection(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func assertNoConnectionArrived(t *testing.T, listener *net.TCPListener) {
	t.Helper()
	if err := listener.SetDeadline(time.Now().Add(acceptWaitMilliseconds * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	connection, err := listener.Accept()
	if err == nil {
		_ = connection.Close()
		t.Fatal("the listener accepted a connection the gate should have refused")
	}
	var networkError net.Error
	if !errors.As(err, &networkError) || !networkError.Timeout() {
		t.Fatalf("accept failed with %v, want a timeout", err)
	}
}

func TestRequestToTheOutpostsOwnServerPasses(t *testing.T) {
	ownServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ownServer.Close)

	client := newGate(t, outbound.Outpost, ownServer.URL).HTTPClient()
	response, err := client.Get(ownServer.URL)
	if err != nil {
		t.Fatalf("request to the listed own server: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d, want %d", response.StatusCode, http.StatusNoContent)
	}
}

func TestRequestToAnUnlistedHostFailsAndOpensNoConnection(t *testing.T) {
	unlisted := listenerThatMustSeeNoConnection(t)

	client := newGate(t, outbound.Outpost, "https://customcode.example.com").HTTPClient()
	response, err := client.Get("http://" + unlisted.Addr().String() + "/")
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("request to an unlisted host succeeded")
	}
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("error %v, want ErrHostNotListed", err)
	}
	assertNoConnectionArrived(t, unlisted)
}

func TestRedirectFromAListedHostToAnUnlistedHostOpensNoConnection(t *testing.T) {
	unlisted := listenerThatMustSeeNoConnection(t)
	ownServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, "http://"+unlisted.Addr().String()+"/", http.StatusFound)
	}))
	t.Cleanup(ownServer.Close)

	client := newGate(t, outbound.Outpost, ownServer.URL).HTTPClient()
	response, err := client.Get(ownServer.URL)
	if err == nil {
		_ = response.Body.Close()
		t.Fatal("the redirect to an unlisted host was followed")
	}
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("error %v, want ErrHostNotListed", err)
	}
	assertNoConnectionArrived(t, unlisted)
}

func TestDialToAListedAddressConnects(t *testing.T) {
	ownServer := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(ownServer.Close)

	gate := newGate(t, outbound.Outpost, ownServer.URL)
	connection, err := gate.DialContext(context.Background(), "tcp", ownServer.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dial to the listed own server: %v", err)
	}
	_ = connection.Close()
}

func TestDialToAnUnlistedAddressFailsAndOpensNoConnection(t *testing.T) {
	unlisted := listenerThatMustSeeNoConnection(t)

	gate := newGate(t, outbound.Server)
	connection, err := gate.DialContext(context.Background(), "tcp", unlisted.Addr().String())
	if err == nil {
		_ = connection.Close()
		t.Fatal("dial to an unlisted address succeeded")
	}
	if !errors.Is(err, outbound.ErrHostNotListed) {
		t.Fatalf("error %v, want ErrHostNotListed", err)
	}
	assertNoConnectionArrived(t, unlisted)
}

func TestEachProgramReachesOnlyTheHostsOfItsOwnConnections(t *testing.T) {
	cases := []struct {
		program outbound.Program
		address string
		listed  bool
	}{
		{outbound.Server, "codeload.github.com:443", true},
		{outbound.Server, "CodeLoad.GitHub.com.:443", true},
		{outbound.Server, "codeload.github.com:80", false},
		{outbound.Server, "api.anthropic.com:443", false},
		{outbound.Server, "update.code.visualstudio.com:443", false},
		{outbound.Server, "github.com:443", false},
		{outbound.Server, "evil-codeload.github.com:443", false},
		{outbound.Server, "customcode.example.com:443", false},
		{outbound.Outpost, "api.anthropic.com:443", true},
		{outbound.Outpost, "update.code.visualstudio.com:443", true},
		{outbound.Outpost, "vscode.download.prss.microsoft.com:443", true},
		{outbound.Outpost, "customcode.example.com:443", true},
		{outbound.Outpost, "customcode.example.com:8000", false},
		{outbound.Outpost, "codeload.github.com:443", false},
		{outbound.Outpost, "github.com:443", false},
		{outbound.Outpost, "release-assets.githubusercontent.com:443", false},
	}
	gates := map[outbound.Program]*outbound.Gate{
		outbound.Server:  newGate(t, outbound.Server),
		outbound.Outpost: newGate(t, outbound.Outpost, "wss://customcode.example.com/ws/outpost/"),
	}
	for _, testCase := range cases {
		err := gates[testCase.program].Check(testCase.address)
		if testCase.listed && err != nil {
			t.Errorf("%s to %s: %v, want it listed", testCase.program, testCase.address, err)
		}
		if !testCase.listed && !errors.Is(err, outbound.ErrHostNotListed) {
			t.Errorf("%s to %s: %v, want ErrHostNotListed", testCase.program, testCase.address, err)
		}
	}
}

func TestOwnServerURLGetsTheDefaultPortOfItsScheme(t *testing.T) {
	cases := []struct {
		ownServerURL string
		address      string
	}{
		{"http://server.example", "server.example:80"},
		{"ws://server.example", "server.example:80"},
		{"https://server.example", "server.example:443"},
		{"wss://server.example", "server.example:443"},
		{"http://server.example:8000/", "server.example:8000"},
		{"http://[::1]:8000", "[::1]:8000"},
	}
	for _, testCase := range cases {
		gate := newGate(t, outbound.Outpost, testCase.ownServerURL)
		if err := gate.Check(testCase.address); err != nil {
			t.Errorf("own server %s, address %s: %v", testCase.ownServerURL, testCase.address, err)
		}
	}
}

func TestGateRefusesAnOwnServerItCannotPlace(t *testing.T) {
	cases := []struct {
		name          string
		program       outbound.Program
		ownServerURLs []string
	}{
		{"the server has no own-server connection", outbound.Server, []string{"https://customcode.example.com"}},
		{"a scheme without a default port", outbound.Outpost, []string{"ftp://customcode.example.com"}},
		{"no host", outbound.Outpost, []string{"https:///path"}},
		{"not a URL", outbound.Outpost, []string{"customcode.example.com"}},
	}
	for _, testCase := range cases {
		if _, err := outbound.NewGate(testCase.program, testCase.ownServerURLs...); err == nil {
			t.Errorf("%s: NewGate accepted %q", testCase.name, testCase.ownServerURLs)
		}
	}
}

func TestGateDialsTCPOnly(t *testing.T) {
	gate := newGate(t, outbound.Outpost, "https://customcode.example.com")
	connection, err := gate.DialContext(context.Background(), "udp", "customcode.example.com:443")
	if err == nil {
		_ = connection.Close()
		t.Fatal("a udp dial passed the gate")
	}
}
