package account_test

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
)

func serverWithABuiltSPA(t *testing.T) setupServer {
	t.Helper()
	bundle, err := web.Load(fstest.MapFS{
		"manifest.json":     {Data: []byte(`{"main.tsx":{"file":"main-AAAA1111.js","isEntry":true,"css":["main-BBBB2222.css"]}}`)},
		"main-AAAA1111.js":  {Data: []byte("")},
		"main-BBBB2222.css": {Data: []byte("")},
	})
	if err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(t.TempDir(), "data")
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	handler, err := httpserver.NewHandler(httpserver.Dependencies{Store: opened, URL: serverURL, Web: bundle})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	return setupServer{store: opened, dataDir: dataDir, handler: handler}
}

func assertStyledLikeTheSPA(t *testing.T, name, body string) {
	t.Helper()
	for _, want := range []string{
		`<link rel="stylesheet" href="/static/main-BBBB2222.css" />`,
		`<meta name="robots" content="noindex" />`,
		`localStorage.getItem("customcode.theme")`,
		`<link rel="icon" type="image/svg+xml" href="/static/icons/favicon.svg" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the %s page lacks %s", name, want)
		}
	}
	if strings.Contains(body, "<script type=\"module\"") || strings.Contains(body, "main-AAAA1111.js") {
		t.Errorf("the %s page loads the SPA script", name)
	}
	if strings.Contains(body, `id="app"`) {
		t.Errorf("the %s page carries the SPA's mount node", name)
	}
}

func TestTheLoginPageLinksTheStylesheetOfTheSPA(t *testing.T) {
	server := serverWithABuiltSPA(t)

	status, body := server.get(account.LoginPath)

	if status != http.StatusOK {
		t.Fatalf("status = %d; want 200", status)
	}
	assertStyledLikeTheSPA(t, "login", body)
	if !strings.Contains(strings.Join(strings.Fields(body), " "), "<title> Log in · customcode </title>") {
		t.Errorf("the login page has another title:\n%s", body)
	}
}

func TestTheSetupPageLinksTheStylesheetOfTheSPA(t *testing.T) {
	server := serverWithABuiltSPA(t)

	valid := httptest.NewRecorder()
	server.handler.ServeHTTP(valid, httptest.NewRequest(http.MethodGet, server.issueLink(t), http.NoBody))
	status, invalidBody := server.get(account.SetupPathPrefix + "no-such-token")

	if valid.Code != http.StatusOK || status != http.StatusNotFound {
		t.Fatalf("statuses = %d and %d; want 200 and 404", valid.Code, status)
	}
	assertStyledLikeTheSPA(t, "setup", valid.Body.String())
	assertStyledLikeTheSPA(t, "invalid setup link", invalidBody)
	if !strings.Contains(strings.Join(strings.Fields(valid.Body.String()), " "), "<title> Set up customcode </title>") {
		t.Errorf("the setup page has another title:\n%s", valid.Body.String())
	}
	if got := valid.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q; want no-referrer", got)
	}
}

func TestWithoutABuiltSPATheLoginPageLinksNoStylesheet(t *testing.T) {
	server := newSetupServer(t)

	status, body := server.get(account.LoginPath)

	if status != http.StatusOK || !strings.Contains(body, `data-testid="login-form"`) {
		t.Fatalf("status = %d, body = %q; want the form", status, body)
	}
	if strings.Contains(body, `rel="stylesheet"`) {
		t.Errorf("the page links a stylesheet no build provides:\n%s", body)
	}
}
