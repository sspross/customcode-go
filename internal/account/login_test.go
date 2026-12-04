package account_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	loginPath      = "/accounts/login/"
	logoutPath     = "/accounts/logout/"
	privatePage    = "/test/private-page"
	privateAPI     = "/api/test/private"
	neutralRefusal = "Please enter a correct username and password."
)

func init() {
	httpserver.Register(func(routes *httpserver.Routes, dependencies httpserver.Dependencies) {
		routes.Handle("GET "+privatePage, account.RequireSessionForPage(dependencies.Store,
			http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte("the private page"))
			})))
		routes.Handle(privateAPI, account.RequireSession(dependencies.Store,
			http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusNoContent)
			})))
	})
}

type call struct {
	method  string
	target  string
	form    url.Values
	cookies []*http.Cookie
	headers map[string]string
	https   bool
}

type reply struct {
	status   int
	location string
	body     string
	cookies  map[string]*http.Cookie
}

func (s setupServer) send(sent call) reply {
	body := http.NoBody
	request := httptest.NewRequest(sent.method, sent.target, body)
	if sent.form != nil {
		request = httptest.NewRequest(sent.method, sent.target, strings.NewReader(sent.form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if sent.method != http.MethodGet {
		request.Header.Set("Origin", serverURL)
	}
	if sent.https {
		request.Header.Set("X-Forwarded-Proto", "https")
	}
	for name, value := range sent.headers {
		request.Header.Set(name, value)
	}
	for _, cookie := range sent.cookies {
		request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	response := recorder.Result()
	defer func() { _ = response.Body.Close() }()
	received := reply{
		status:   response.StatusCode,
		location: response.Header.Get("Location"),
		body:     recorder.Body.String(),
		cookies:  map[string]*http.Cookie{},
	}
	for _, cookie := range response.Cookies() {
		received.cookies[cookie.Name] = cookie
	}
	return received
}

func (s setupServer) withAccount(t *testing.T) setupServer {
	t.Helper()
	if response := s.post(s.issueLink(t), "owner", chosenPassword); response.status != http.StatusSeeOther {
		t.Fatalf("create account: status = %d; want 303", response.status)
	}
	return s
}

func (s setupServer) logIn(username, password, next string) reply {
	return s.send(call{method: http.MethodPost, target: loginPath, https: true,
		form: url.Values{"username": {username}, "password": {password}, "next": {next}}})
}

type browser struct {
	session *http.Cookie
	csrf    *http.Cookie
}

func (b browser) cookies() []*http.Cookie {
	return []*http.Cookie{b.session, b.csrf}
}

func (s setupServer) loggedIn(t *testing.T) browser {
	t.Helper()
	received := s.logIn("owner", chosenPassword, "")
	session, csrf := received.cookies["sessionid"], received.cookies["csrftoken"]
	if received.status != http.StatusSeeOther || session == nil || csrf == nil {
		t.Fatalf("log in: status = %d, cookies = %v; want 303 with sessionid and csrftoken", received.status, received.cookies)
	}
	return browser{session: session, csrf: csrf}
}

func assertDetail(t *testing.T, received reply, status int, detail string) {
	t.Helper()
	var decoded map[string]string
	if err := json.Unmarshal([]byte(received.body), &decoded); err != nil {
		t.Fatalf("status = %d, body = %q: not a JSON object: %v", received.status, received.body, err)
	}
	if received.status != status || len(decoded) != 1 || decoded["detail"] != detail {
		t.Fatalf("status = %d, body = %q; want %d and only detail %q", received.status, received.body, status, detail)
	}
}

func TestTheLoginPageShowsAFormThatCarriesNext(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	received := server.send(call{method: http.MethodGet, target: loginPath + "?next=/test/private-page%3Ftab%3D1"})

	if received.status != http.StatusOK {
		t.Fatalf("status = %d; want 200", received.status)
	}
	for _, want := range []string{
		`data-testid="login-form"`, `name="username"`, `name="password"`,
		`<input type="hidden" name="next" value="/test/private-page?tab=1">`,
	} {
		if !strings.Contains(received.body, want) {
			t.Errorf("body lacks %q: %q", want, received.body)
		}
	}
}

func TestWithNoAccountEveryLoginIsRefusedAndPointsAtTheSetupLinkCommand(t *testing.T) {
	server := newSetupServer(t)

	for _, username := range []string{"owner", "", "admin"} {
		received := server.logIn(username, chosenPassword, "")

		if received.status != http.StatusOK || received.location != "" || len(received.cookies) != 0 {
			t.Fatalf("username %q: status = %d, Location = %q, cookies = %v; want the form again and no cookie",
				username, received.status, received.location, received.cookies)
		}
		if !strings.Contains(received.body, "customcode setup-link") || !strings.Contains(received.body, "<form") {
			t.Fatalf("username %q: body = %q; want the form and the setup-link command", username, received.body)
		}
	}
}

func TestRightCredentialsLogInAndLandOnNext(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	received := server.logIn("owner", chosenPassword, "/test/private-page?tab=1")

	if received.status != http.StatusSeeOther || received.location != "/test/private-page?tab=1" {
		t.Fatalf("status = %d, Location = %q; want 303 to next", received.status, received.location)
	}
	session := received.cookies["sessionid"]
	if session == nil {
		t.Fatal("no session cookie")
	}
	if !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode || session.Path != "/" || session.MaxAge != 400*24*60*60 {
		t.Fatalf("session cookie = %+v; want HttpOnly, Secure over https, Lax, path /, 400 days", session)
	}
	page := server.send(call{method: http.MethodGet, target: privatePage, cookies: []*http.Cookie{session}})
	if page.status != http.StatusOK || page.body != "the private page" {
		t.Fatalf("the private page with the cookie: status = %d, body = %q; want 200", page.status, page.body)
	}
}

func TestOverPlainHTTPTheCookiesAreNotSecure(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	received := server.send(call{method: http.MethodPost, target: loginPath,
		form: url.Values{"username": {"owner"}, "password": {chosenPassword}}})

	if received.status != http.StatusSeeOther || received.location != "/" {
		t.Fatalf("status = %d, Location = %q; want 303 to /", received.status, received.location)
	}
	for _, name := range []string{"sessionid", "csrftoken"} {
		if cookie := received.cookies[name]; cookie == nil || cookie.Secure {
			t.Errorf("%s = %+v; want it set and not Secure", name, cookie)
		}
	}
}

func TestWrongCredentialsShowOneNeutralMessage(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	wrongPassword := server.logIn("owner", "wrong horse battery staple", "/test/private-page")
	wrongUsername := server.logIn("somebody", chosenPassword, "/test/private-page")
	wrongCase := server.logIn("Owner", chosenPassword, "/test/private-page")

	for name, received := range map[string]reply{"wrong password": wrongPassword, "wrong username": wrongUsername, "wrong case": wrongCase} {
		if received.status != http.StatusOK || len(received.cookies) != 0 || !strings.Contains(received.body, neutralRefusal) {
			t.Errorf("%s: status = %d, cookies = %v, body = %q; want the form with %q and no cookie",
				name, received.status, received.cookies, received.body, neutralRefusal)
		}
		if strings.Contains(received.body, "horse battery staple") {
			t.Errorf("%s: the page echoes the password", name)
		}
		if !strings.Contains(received.body, `name="next" value="/test/private-page"`) {
			t.Errorf("%s: the form lost next: %q", name, received.body)
		}
	}
	if withoutName := strings.ReplaceAll(wrongUsername.body, "somebody", "owner"); withoutName != wrongPassword.body {
		t.Errorf("a wrong username and a wrong password answer differently:\n%q\n%q", wrongUsername.body, wrongPassword.body)
	}
}

func TestNextCannotRedirectOffSite(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	for _, next := range []string{
		"https://evil.example/", "//evil.example/", "/\\evil.example/", "\\\\evil.example", "http:evil.example",
		"/\t/evil.example", "/\n/evil.example", " //evil.example", "evil.example", "javascript:alert(1)", "",
		"https://customcode.example.com/test/private-page",
	} {
		received := server.logIn("owner", chosenPassword, next)

		if received.status != http.StatusSeeOther || received.location != "/" {
			t.Errorf("next %q: status = %d, Location = %q; want 303 to /", next, received.status, received.location)
		}
	}
}

func TestWithoutASessionAPageRedirectsToTheLoginPageAndTheAPIAnswers401(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	stale := []*http.Cookie{{Name: "sessionid", Value: "bm90LWEtc2Vzc2lvbi10b2tlbi1hdC1hbGwtanVzdC10ZXh0"}}

	for name, cookies := range map[string][]*http.Cookie{"no cookie": nil, "an unknown cookie": stale} {
		page := server.send(call{method: http.MethodGet, target: privatePage + "?tab=1&x=a+b", cookies: cookies})
		if page.status != http.StatusFound || page.location != "/accounts/login/?next=/test/private-page%3Ftab%3D1%26x%3Da%2Bb" {
			t.Errorf("%s: page status = %d, Location = %q; want 302 to the login page with next", name, page.status, page.location)
		}
		if strings.Contains(page.body, "the private page") {
			t.Errorf("%s: the redirect carries the page", name)
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			assertDetail(t, server.send(call{method: method, target: privateAPI, cookies: cookies}), http.StatusUnauthorized, "Unauthorized")
		}
	}
}

func TestTheLoginPageFollowsTheRedirectOfAPrivatePage(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	redirect := server.send(call{method: http.MethodGet, target: privatePage + "?tab=1"})

	form := server.send(call{method: http.MethodGet, target: redirect.location})

	if !strings.Contains(form.body, `name="next" value="/test/private-page?tab=1"`) {
		t.Fatalf("body = %q; want next carried into the form", form.body)
	}
}

func TestAnUnsafeAPIRequestNeedsTheCSRFHeader(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	visitor := server.loggedIn(t)
	other := server.loggedIn(t)
	if visitor.csrf.HttpOnly || visitor.csrf.Path != "/" || visitor.csrf.SameSite != http.SameSiteLaxMode {
		t.Fatalf("csrftoken = %+v; want script-readable, path /, Lax", visitor.csrf)
	}

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		without := server.send(call{method: method, target: privateAPI, cookies: visitor.cookies()})
		assertDetail(t, without, http.StatusForbidden, "CSRF check Failed")

		wrong := server.send(call{method: method, target: privateAPI, cookies: visitor.cookies(),
			headers: map[string]string{"X-CSRFToken": other.csrf.Value}})
		assertDetail(t, wrong, http.StatusForbidden, "CSRF check Failed")

		with := server.send(call{method: method, target: privateAPI, cookies: visitor.cookies(),
			headers: map[string]string{"X-CSRFToken": visitor.csrf.Value}})
		if with.status != http.StatusNoContent {
			t.Errorf("%s with the header: status = %d, body = %q; want 204", method, with.status, with.body)
		}
	}
	read := server.send(call{method: http.MethodGet, target: privateAPI, cookies: visitor.cookies()})
	if read.status != http.StatusNoContent {
		t.Fatalf("GET without the header: status = %d; want 204", read.status)
	}
}

func TestAPrivatePageHandsOutTheCSRFCookieOfItsSession(t *testing.T) {
	server := newSetupServer(t)
	created := server.post(server.issueLink(t), "owner", chosenPassword)

	page := server.send(call{method: http.MethodGet, target: privatePage, cookies: []*http.Cookie{created.cookie}})

	csrf := page.cookies["csrftoken"]
	if page.status != http.StatusOK || csrf == nil || csrf.HttpOnly {
		t.Fatalf("status = %d, csrftoken = %+v; want 200 and a script-readable cookie", page.status, csrf)
	}
	write := server.send(call{method: http.MethodPost, target: privateAPI, cookies: []*http.Cookie{created.cookie, csrf},
		headers: map[string]string{"X-CSRFToken": csrf.Value}})
	if write.status != http.StatusNoContent {
		t.Fatalf("POST with that token: status = %d, body = %q; want 204", write.status, write.body)
	}
}

func TestTheLoginSurvivesAServerRestart(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	visitor := server.loggedIn(t)
	if err := server.store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	reopened, err := store.Open(context.Background(), server.dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	handler, err := httpserver.NewHandler(httpserver.Dependencies{Store: reopened, URL: serverURL})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	restarted := setupServer{store: reopened, dataDir: server.dataDir, handler: handler}

	write := restarted.send(call{method: http.MethodPost, target: privateAPI, cookies: visitor.cookies(),
		headers: map[string]string{"X-CSRFToken": visitor.csrf.Value}})
	if write.status != http.StatusNoContent {
		t.Fatalf("POST after the restart: status = %d, body = %q; want 204", write.status, write.body)
	}
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	visitor := server.loggedIn(t)
	elsewhere := server.loggedIn(t)

	received := server.send(call{method: http.MethodPost, target: logoutPath, cookies: visitor.cookies(),
		form: url.Values{"csrfmiddlewaretoken": {visitor.csrf.Value}}})

	if received.status != http.StatusSeeOther || received.location != loginPath {
		t.Fatalf("status = %d, Location = %q; want 303 to the login page", received.status, received.location)
	}
	for _, name := range []string{"sessionid", "csrftoken"} {
		if cookie := received.cookies[name]; cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
			t.Errorf("%s = %+v; want it deleted", name, cookie)
		}
	}
	assertDetail(t, server.send(call{method: http.MethodGet, target: privateAPI, cookies: visitor.cookies()}),
		http.StatusUnauthorized, "Unauthorized")
	if page := server.send(call{method: http.MethodGet, target: privatePage, cookies: visitor.cookies()}); page.status != http.StatusFound {
		t.Fatalf("the private page with the ended session: status = %d; want 302", page.status)
	}
	if still := server.send(call{method: http.MethodGet, target: privateAPI, cookies: elsewhere.cookies()}); still.status != http.StatusNoContent {
		t.Fatalf("the other browser's session: status = %d; want 204", still.status)
	}
}

func TestLogoutWithoutTheTokenIsRefusedAndKeepsTheSession(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	visitor := server.loggedIn(t)
	other := server.loggedIn(t)

	for name, form := range map[string]url.Values{
		"no field":             {},
		"another session's":    {"csrfmiddlewaretoken": {other.csrf.Value}},
		"an empty field value": {"csrfmiddlewaretoken": {""}},
	} {
		received := server.send(call{method: http.MethodPost, target: logoutPath, cookies: visitor.cookies(), form: form})
		assertDetail(t, received, http.StatusForbidden, "CSRF check Failed")
		if len(received.cookies) != 0 {
			t.Errorf("%s: cookies = %v; want none touched", name, received.cookies)
		}
	}
	if still := server.send(call{method: http.MethodGet, target: privateAPI, cookies: visitor.cookies()}); still.status != http.StatusNoContent {
		t.Fatalf("the session after refused logouts: status = %d; want 204", still.status)
	}
}

func TestLogoutWithoutASessionGoesToTheLoginPage(t *testing.T) {
	server := newSetupServer(t).withAccount(t)

	received := server.send(call{method: http.MethodPost, target: logoutPath, form: url.Values{}})

	if received.status != http.StatusSeeOther || received.location != loginPath {
		t.Fatalf("status = %d, Location = %q; want 303 to the login page", received.status, received.location)
	}
}
