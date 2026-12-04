package webroutes_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/web"
	_ "github.com/sspross/customcode-go/internal/webroutes"
)

const serverURL = "https://customcode.example.com"

type server struct {
	store   *store.Store
	handler http.Handler
}

func newServer(t *testing.T) server {
	t.Helper()
	bundle, err := web.Load(fstest.MapFS{
		"manifest.json":        {Data: []byte(`{"main.tsx":{"file":"main-AAAA1111.js","isEntry":true,"css":["main-BBBB2222.css"]}}`)},
		"main-AAAA1111.js":     {Data: []byte("console.log('main');")},
		"main-BBBB2222.css":    {Data: []byte("body{margin:0}")},
		"manifest.webmanifest": {Data: []byte(`{"name":"customcode"}`)},
		"icons/favicon.svg":    {Data: []byte(`<svg/>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	handler, err := httpserver.NewHandler(httpserver.Dependencies{Store: opened, URL: serverURL, Web: bundle})
	if err != nil {
		t.Fatal(err)
	}
	return server{store: opened, handler: handler}
}

type reply struct {
	status   int
	location string
	body     string
	cookies  []*http.Cookie
}

func (s server) get(path string, cookies ...*http.Cookie) reply {
	request := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	return reply{
		status:   recorder.Code,
		location: recorder.Header().Get("Location"),
		body:     recorder.Body.String(),
		cookies:  (&http.Response{Header: recorder.Header()}).Cookies(),
	}
}

func (s server) logIn(t *testing.T) *http.Cookie {
	t.Helper()
	link, err := account.IssueSetupLink(context.Background(), s.store, serverURL)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link, serverURL+account.SetupPathPrefix)
	sessionToken, err := account.CreateWithSetupToken(context.Background(), s.store, token, "owner", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: account.SessionCookieName, Value: sessionToken}
}

func TestLoggedInTheRootIsTheAppPageWithTheBundleTags(t *testing.T) {
	running := newServer(t)

	response := running.get("/", running.logIn(t))

	body := response.body
	if response.status != http.StatusOK {
		t.Fatalf("status %d, want 200: %s", response.status, body)
	}
	for _, want := range []string{
		`<div id="app"></div>`,
		`<script type="module" src="/static/main-AAAA1111.js"></script>`,
		`<link rel="stylesheet" href="/static/main-BBBB2222.css" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	var csrfCookieIsSet bool
	for _, cookie := range response.cookies {
		csrfCookieIsSet = csrfCookieIsSet || (cookie.Name == "csrftoken" && cookie.Value != "" && !cookie.HttpOnly)
	}
	if !csrfCookieIsSet {
		t.Error("the page load sets no script-readable csrftoken cookie")
	}
}

func TestLoggedOutTheRootRedirectsToTheLoginPage(t *testing.T) {
	response := newServer(t).get("/")

	if response.status != http.StatusFound || response.location != "/accounts/login/?next=/" {
		t.Errorf("status %d, Location %q; want 302 to /accounts/login/?next=/", response.status, response.location)
	}
	if strings.Contains(response.body, `id="app"`) {
		t.Error("the redirect carries the app page")
	}
}

func TestLoggedOutTheStaticFilesTheLoginPageNeedsAreServed(t *testing.T) {
	running := newServer(t)

	for _, path := range []string{
		"/static/main-BBBB2222.css",
		"/static/manifest.webmanifest",
		"/static/icons/favicon.svg",
		"/static/main-AAAA1111.js",
	} {
		response := running.get(path)
		if response.status != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, response.status)
		}
	}
}

func TestOnlyTheRootIsTheAppPage(t *testing.T) {
	running := newServer(t)
	session := running.logIn(t)

	for _, path := range []string{"/workspace", "/index.html", "/static/", "/static/no-such-file.js"} {
		response := running.get(path, session)
		if response.status != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, response.status)
		}
	}
}
