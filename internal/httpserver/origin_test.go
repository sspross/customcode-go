package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sspross/customcode-go/internal/httpserver"
)

type request struct {
	method    string
	path      string
	origin    string
	websocket bool
}

func answer(t *testing.T, handler http.Handler, sent request) *httptest.ResponseRecorder {
	t.Helper()
	httpRequest := httptest.NewRequest(sent.method, sent.path, http.NoBody)
	if sent.origin != "" {
		httpRequest.Header.Set("Origin", sent.origin)
	}
	if sent.websocket {
		httpRequest.Header.Set("Connection", "Upgrade")
		httpRequest.Header.Set("Upgrade", "websocket")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httpRequest)
	return recorder
}

func handlerCountingCalls(t *testing.T, url string, calls *int) http.Handler {
	t.Helper()
	handler, err := httpserver.NewHandlerWith(httpserver.Dependencies{URL: url},
		func(routes *httpserver.Routes, _ httpserver.Dependencies) {
			reached := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				*calls++
				writer.WriteHeader(http.StatusNoContent)
			})
			routes.Handle("/checked", reached)
			routes.HandleWithoutOriginCheck("/unchecked", reached)
		})
	if err != nil {
		t.Fatalf("NewHandlerWith: %v", err)
	}
	return handler
}

func TestUnsafeMethodIsRefusedForAForeignOriginAndPassesForTheConfiguredAndTheLoopbackOnes(t *testing.T) {
	cases := []struct {
		method     string
		origin     string
		wantStatus int
	}{
		{"POST", "https://foreign.example", 403},
		{"POST", "http://customcode.example.com", 403},
		{"POST", "https://customcode.example.com.foreign.example", 403},
		{"POST", "https://localhost.foreign.example", 403},
		{"POST", "null", 403},
		{"PUT", "https://foreign.example", 403},
		{"PATCH", "https://foreign.example", 403},
		{"DELETE", "https://foreign.example", 403},
		{"POST", "https://customcode.example.com", 204},
		{"POST", "https://customcode.example.com:443", 204},
		{"POST", "https://CUSTOMCODE.example.com", 204},
		{"POST", "http://localhost:8000", 204},
		{"POST", "http://127.0.0.1:8000", 204},
		{"POST", "http://localhost:9123", 204},
		{"POST", "", 204},
		{"DELETE", "https://customcode.example.com", 204},
	}
	for _, testCase := range cases {
		calls := 0
		handler := handlerCountingCalls(t, "https://customcode.example.com", &calls)

		recorder := answer(t, handler, request{method: testCase.method, path: "/checked", origin: testCase.origin})

		wantCalls := 0
		if testCase.wantStatus == 204 {
			wantCalls = 1
		}
		if recorder.Code != testCase.wantStatus || calls != wantCalls {
			t.Errorf("%s with Origin %q: status = %d, handler calls = %d; want %d and %d",
				testCase.method, testCase.origin, recorder.Code, calls, testCase.wantStatus, wantCalls)
		}
	}
}

func TestRefusalIsJSONWithADetailSentence(t *testing.T) {
	calls := 0
	handler := handlerCountingCalls(t, "https://customcode.example.com", &calls)

	recorder := answer(t, handler, request{method: "POST", path: "/checked", origin: "https://foreign.example"})

	wantBody := `{"detail":"Origin check failed"}` + "\n"
	if recorder.Body.String() != wantBody || recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("body = %q, Content-Type = %q; want %q as application/json",
			recorder.Body.String(), recorder.Header().Get("Content-Type"), wantBody)
	}
}

func TestWebSocketUpgradeIsRefusedBeforeTheHandlerForAForeignOrMissingOrigin(t *testing.T) {
	cases := []struct {
		origin     string
		wantStatus int
	}{
		{"https://foreign.example", 403},
		{"", 403},
		{"https://customcode.example.com", 204},
		{"http://localhost:8000", 204},
		{"http://127.0.0.1:8000", 204},
	}
	for _, testCase := range cases {
		calls := 0
		handler := handlerCountingCalls(t, "https://customcode.example.com", &calls)

		recorder := answer(t, handler, request{method: "GET", path: "/checked", origin: testCase.origin, websocket: true})

		wantCalls := 0
		if testCase.wantStatus == 204 {
			wantCalls = 1
		}
		if recorder.Code != testCase.wantStatus || calls != wantCalls {
			t.Errorf("upgrade with Origin %q: status = %d, handler calls = %d; want %d and %d",
				testCase.origin, recorder.Code, calls, testCase.wantStatus, wantCalls)
		}
	}
}

func TestSafeMethodsAreNotOriginChecked(t *testing.T) {
	for _, method := range []string{"GET", "HEAD", "OPTIONS"} {
		calls := 0
		handler := handlerCountingCalls(t, "https://customcode.example.com", &calls)

		recorder := answer(t, handler, request{method: method, path: "/checked", origin: "https://foreign.example"})

		if recorder.Code != 204 || calls != 1 {
			t.Errorf("%s: status = %d, handler calls = %d; want 204 and 1", method, recorder.Code, calls)
		}
	}
}

func TestRouteRegisteredWithoutOriginCheckTakesAnUpgradeAndAPostFromAnywhere(t *testing.T) {
	for _, sent := range []request{
		{method: "GET", path: "/unchecked", websocket: true},
		{method: "GET", path: "/unchecked", origin: "https://foreign.example", websocket: true},
		{method: "POST", path: "/unchecked", origin: "https://foreign.example"},
	} {
		calls := 0
		handler := handlerCountingCalls(t, "https://customcode.example.com", &calls)

		recorder := answer(t, handler, sent)

		if recorder.Code != 204 || calls != 1 {
			t.Errorf("%+v: status = %d, handler calls = %d; want 204 and 1", sent, recorder.Code, calls)
		}
	}
}

func TestCanonicalURL(t *testing.T) {
	cases := []struct {
		given string
		want  string
	}{
		{"https://customcode.example.com", "https://customcode.example.com"},
		{"https://customcode.example.com/", "https://customcode.example.com"},
		{"HTTPS://Customcode.Example.com:443", "https://customcode.example.com"},
		{"http://customcode.example.com:80", "http://customcode.example.com"},
		{"http://customcode.example.com:443", "http://customcode.example.com:443"},
		{"http://localhost:8000", "http://localhost:8000"},
		{"http://[::1]:8000", "http://[::1]:8000"},
	}
	for _, testCase := range cases {
		got, err := httpserver.CanonicalURL(testCase.given)
		if err != nil || got != testCase.want {
			t.Errorf("CanonicalURL(%q) = %q, %v; want %q", testCase.given, got, err, testCase.want)
		}
	}
}

func TestCanonicalURLRefusesWhatIsNotAnOrigin(t *testing.T) {
	for _, given := range []string{
		"",
		"customcode.example.com",
		"ftp://customcode.example.com",
		"https://",
		"https://customcode.example.com/app",
		"https://customcode.example.com?next=1",
		"https://customcode.example.com#top",
		"https://user@customcode.example.com",
	} {
		if got, err := httpserver.CanonicalURL(given); err == nil {
			t.Errorf("CanonicalURL(%q) = %q, no error; want an error", given, got)
		}
	}
}

func TestHandlerIsRefusedForAnUnusableURL(t *testing.T) {
	_, err := httpserver.NewHandlerWith(httpserver.Dependencies{URL: "customcode.example.com"})

	want := `URL "customcode.example.com": want http:// or https:// followed by a host and nothing after it`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v; want %q", err, want)
	}
}
