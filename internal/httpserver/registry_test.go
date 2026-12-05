package httpserver_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/httpserver"
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.HandleFunc("GET /test/registered", func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte("registered for " + dependencies.URL))
		})
	})
}

func TestHandlerServesEveryRegisteredRouteSetAndHandsItTheDependencies(t *testing.T) {
	handler, err := httpserver.NewHandler(httpserver.Dependencies{URL: "https://customcode.example.com/"})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	recorder := answer(t, handler, request{method: "GET", path: "/test/registered"})

	want := "registered for https://customcode.example.com"
	if recorder.Code != 200 || recorder.Body.String() != want {
		t.Fatalf("status = %d, body = %q; want 200 and %q", recorder.Code, recorder.Body.String(), want)
	}
}

func TestHealthEndpointAnswersWithoutAnyFeature(t *testing.T) {
	handler, err := httpserver.NewHandler(httpserver.Dependencies{URL: "http://localhost:8000"})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	recorder := answer(t, handler, request{method: "GET", path: "/healthz"})

	if recorder.Code != 200 || recorder.Body.String() != "ok\n" {
		t.Fatalf("status = %d, body = %q; want 200 and %q", recorder.Code, recorder.Body.String(), "ok\n")
	}
}

func TestRequestIsHTTPSOverTLSOrWhenTheTerminatorSaysSo(t *testing.T) {
	plain := httptest.NewRequest("GET", "/", http.NoBody)
	forwardedHTTPS := httptest.NewRequest("GET", "/", http.NoBody)
	forwardedHTTPS.Header.Set("X-Forwarded-Proto", "https")
	forwardedHTTP := httptest.NewRequest("GET", "/", http.NoBody)
	forwardedHTTP.Header.Set("X-Forwarded-Proto", "http")
	overTLS := httptest.NewRequest("GET", "/", http.NoBody)
	overTLS.TLS = &tls.ConnectionState{}

	cases := []struct {
		name    string
		request *http.Request
		want    bool
	}{
		{"plain", plain, false},
		{"X-Forwarded-Proto: https", forwardedHTTPS, true},
		{"X-Forwarded-Proto: http", forwardedHTTP, false},
		{"TLS", overTLS, true},
	}
	for _, testCase := range cases {
		if got := httpserver.RequestIsHTTPS(testCase.request); got != testCase.want {
			t.Errorf("%s: RequestIsHTTPS = %v; want %v", testCase.name, got, testCase.want)
		}
	}
}

func TestRegisteredPatternsListsEveryPatternOfEveryRegisteredRouteSet(t *testing.T) {
	patterns := httpserver.RegisteredPatterns()

	for _, want := range []string{"GET /healthz", "GET /test/registered"} {
		if !slices.Contains(patterns, want) {
			t.Errorf("patterns = %q, want them to hold %q", patterns, want)
		}
	}
}
