package account_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	serverURL       = "https://customcode.example.com"
	invalidLinkText = "This link is no longer valid"
	chosenPassword  = "correct horse battery staple"
)

type setupServer struct {
	store   *store.Store
	dataDir string
	handler http.Handler
}

func newSetupServer(t *testing.T) setupServer {
	t.Helper()
	dataDir := filepath.Join(t.TempDir(), "data")
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	handler, err := httpserver.NewHandler(httpserver.Dependencies{Store: opened, URL: serverURL})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	return setupServer{store: opened, dataDir: dataDir, handler: handler}
}

func (s setupServer) issueLink(t *testing.T) string {
	t.Helper()
	link, err := account.IssueSetupLink(context.Background(), s.store, serverURL)
	if err != nil {
		t.Fatalf("issue setup link: %v", err)
	}
	if !strings.HasPrefix(link, serverURL+"/accounts/setup/") {
		t.Fatalf("link = %q; want it under %s/accounts/setup/", link, serverURL)
	}
	return link
}

func (s setupServer) get(link string) (int, string) {
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, link, http.NoBody))
	return recorder.Code, recorder.Body.String()
}

type answer struct {
	status   int
	location string
	body     string
	cookie   *http.Cookie
}

func answerOf(recorder *httptest.ResponseRecorder) answer {
	response := recorder.Result()
	defer func() { _ = response.Body.Close() }()
	return answer{
		status:   response.StatusCode,
		location: response.Header.Get("Location"),
		body:     recorder.Body.String(),
		cookie:   sessionCookie(response),
	}
}

func (s setupServer) post(link, username, password string) answer {
	form := url.Values{"username": {username}, "password": {password}}
	request := httptest.NewRequest(http.MethodPost, link, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", serverURL)
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	return answerOf(recorder)
}

func (s setupServer) accountExists(t *testing.T) bool {
	t.Helper()
	exists, err := account.Exists(context.Background(), s.store)
	if err != nil {
		t.Fatalf("exists: %v", err)
	}
	return exists
}

func sessionCookie(response *http.Response) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == "sessionid" {
			return cookie
		}
	}
	return nil
}

func assertInvalidLinkPage(t *testing.T, status int, body string) {
	t.Helper()
	if status != http.StatusNotFound || !strings.Contains(body, invalidLinkText) {
		t.Fatalf("status = %d, body = %q; want 404 and %q", status, body, invalidLinkText)
	}
	if strings.Contains(body, "<form") {
		t.Fatalf("an invalid link still shows a form: %q", body)
	}
}

func TestTheIssuedLinkShowsAFormForUsernameAndPassword(t *testing.T) {
	server := newSetupServer(t)

	status, body := server.get(server.issueLink(t))

	if status != http.StatusOK {
		t.Fatalf("status = %d; want 200", status)
	}
	for _, want := range []string{`<form method="post"`, `name="username"`, `type="password" name="password"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q:\n%s", want, body)
		}
	}
}

func TestAWrongTokenShowsTheInvalidLinkPageAndCreatesNothing(t *testing.T) {
	server := newSetupServer(t)
	server.issueLink(t)
	wrongLink := serverURL + "/accounts/setup/not-the-token"

	status, body := server.get(wrongLink)
	assertInvalidLinkPage(t, status, body)

	response := server.post(wrongLink, "owner", chosenPassword)
	assertInvalidLinkPage(t, response.status, response.body)
	if response.cookie != nil {
		t.Fatal("a wrong token got a session cookie")
	}
	if server.accountExists(t) {
		t.Fatal("a wrong token created an account")
	}
}

func TestALinkIsInvalidBeforeAnyWasIssued(t *testing.T) {
	server := newSetupServer(t)

	status, body := server.get(serverURL + "/accounts/setup/")
	if status != http.StatusNotFound {
		t.Fatalf("empty token: status = %d, body = %q; want 404", status, body)
	}
	response := server.post(serverURL+"/accounts/setup/anything", "owner", chosenPassword)
	assertInvalidLinkPage(t, response.status, response.body)
	if server.accountExists(t) {
		t.Fatal("an account was created without a setup link")
	}
}

func TestIssuingASecondLinkLeavesOnlyTheSecondWorking(t *testing.T) {
	server := newSetupServer(t)
	first := server.issueLink(t)
	second := server.issueLink(t)

	status, body := server.get(first)
	assertInvalidLinkPage(t, status, body)
	response := server.post(first, "owner", chosenPassword)
	assertInvalidLinkPage(t, response.status, response.body)
	if server.accountExists(t) {
		t.Fatal("the invalidated link created an account")
	}

	if status, _ := server.get(second); status != http.StatusOK {
		t.Fatalf("second link: status = %d; want 200", status)
	}
}

func TestPostingTheFormCreatesTheAccountConsumesTheTokenAndLogsTheBrowserIn(t *testing.T) {
	server := newSetupServer(t)
	link := server.issueLink(t)

	response := server.post(link, "owner", chosenPassword)

	if response.status != http.StatusSeeOther || response.location != "/" {
		t.Fatalf("status = %d, Location = %q, body = %q; want 303 to /", response.status, response.location, response.body)
	}
	if !server.accountExists(t) {
		t.Fatal("no account after the form was posted")
	}
	cookie := response.cookie
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge <= 0 || !cookie.Secure {
		t.Fatalf("cookie = %+v; want HttpOnly, SameSite=Lax, Path=/, a Max-Age and Secure over https", cookie)
	}
	valid, err := account.SessionIsValid(context.Background(), server.store, cookie.Value)
	if err != nil || !valid {
		t.Fatalf("session valid = %v (%v); want true", valid, err)
	}
	if valid, err := account.SessionIsValid(context.Background(), server.store, "another-value"); err != nil || valid {
		t.Fatalf("made-up session valid = %v (%v); want false", valid, err)
	}

	status, body := server.get(link)
	assertInvalidLinkPage(t, status, body)
}

func TestTheSessionCookieIsSecureOnlyWhenTheRequestCameOverHTTPS(t *testing.T) {
	cases := []struct {
		name, forwardedProto string
		wantSecure           bool
	}{
		{"plain http", "", false},
		{"https at the terminator", "https", true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := newSetupServer(t)
			path := strings.TrimPrefix(server.issueLink(t), serverURL)
			form := url.Values{"username": {"owner"}, "password": {chosenPassword}}
			request := httptest.NewRequest(http.MethodPost, "http://localhost:8000"+path, strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if testCase.forwardedProto != "" {
				request.Header.Set("X-Forwarded-Proto", testCase.forwardedProto)
			}
			recorder := httptest.NewRecorder()

			server.handler.ServeHTTP(recorder, request)

			cookie := answerOf(recorder).cookie
			if cookie == nil || cookie.Secure != testCase.wantSecure {
				t.Fatalf("cookie = %+v; want Secure = %v", cookie, testCase.wantSecure)
			}
		})
	}
}

func (s setupServer) usernames(t *testing.T) []string {
	t.Helper()
	var usernames []string
	rows, err := s.store.DB().QueryContext(context.Background(), "SELECT username FROM account")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			t.Fatalf("scan: %v", err)
		}
		usernames = append(usernames, username)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return usernames
}

func TestAUsedLinkChangesNothing(t *testing.T) {
	server := newSetupServer(t)
	usedLink := server.issueLink(t)
	if response := server.post(usedLink, "owner", chosenPassword); response.status != http.StatusSeeOther {
		t.Fatalf("first account: status = %d; want 303", response.status)
	}

	reused := server.post(usedLink, "intruder", "another password")

	assertInvalidLinkPage(t, reused.status, reused.body)
	if reused.cookie != nil {
		t.Fatal("a refused request got a session cookie")
	}
	if usernames := server.usernames(t); len(usernames) != 1 || usernames[0] != "owner" {
		t.Fatalf("accounts = %v; want only owner", usernames)
	}
}

func TestALinkIssuedWhileAnAccountExistsReplacesItAndEndsEverySession(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	earlier := server.loggedIn(t)
	link := server.issueLink(t)

	if valid, err := account.SessionIsValid(context.Background(), server.store, earlier.session.Value); err != nil || !valid {
		t.Fatalf("session after the link was issued: valid = %v (%v); want true", valid, err)
	}
	if received := server.logIn("owner", chosenPassword, ""); received.status != http.StatusSeeOther {
		t.Fatalf("the old password after the link was issued: status = %d; want 303", received.status)
	}

	replaced := server.post(link, "keeper", "a brand new long password")

	if replaced.status != http.StatusSeeOther || replaced.cookie == nil {
		t.Fatalf("use the link: status = %d, cookie = %v; want 303 with a session cookie", replaced.status, replaced.cookie)
	}
	if usernames := server.usernames(t); len(usernames) != 1 || usernames[0] != "keeper" {
		t.Fatalf("accounts = %v; want only keeper", usernames)
	}
	if valid, err := account.SessionIsValid(context.Background(), server.store, earlier.session.Value); err != nil || valid {
		t.Fatalf("the earlier session: valid = %v (%v); want false", valid, err)
	}
	if valid, err := account.SessionIsValid(context.Background(), server.store, replaced.cookie.Value); err != nil || !valid {
		t.Fatalf("the session of the link's user: valid = %v (%v); want true", valid, err)
	}
	if received := server.logIn("owner", chosenPassword, ""); received.status != http.StatusOK || len(received.cookies) != 0 {
		t.Fatalf("the old credentials: status = %d, cookies = %v; want the form again", received.status, received.cookies)
	}
	if received := server.logIn("keeper", "a brand new long password", ""); received.status != http.StatusSeeOther {
		t.Fatalf("the new credentials: status = %d; want 303", received.status)
	}
	again := server.post(link, "intruder", "another password")
	assertInvalidLinkPage(t, again.status, again.body)
}

func TestARefusedFormOnAResetLinkKeepsTheOldCredentials(t *testing.T) {
	server := newSetupServer(t).withAccount(t)
	earlier := server.loggedIn(t)
	link := server.issueLink(t)

	refused := server.post(link, "keeper", "short")

	if refused.status != http.StatusUnprocessableEntity {
		t.Fatalf("a refused form: status = %d; want 422", refused.status)
	}
	if refused.cookie != nil {
		t.Fatal("a refused form got a session cookie")
	}
	if valid, err := account.SessionIsValid(context.Background(), server.store, earlier.session.Value); err != nil || !valid {
		t.Fatalf("the earlier session: valid = %v (%v); want true", valid, err)
	}
	if received := server.logIn("owner", chosenPassword, ""); received.status != http.StatusSeeOther {
		t.Fatalf("the old credentials: status = %d; want 303", received.status)
	}
}

func TestThePasswordIsNotStoredInClear(t *testing.T) {
	server := newSetupServer(t)
	link := server.issueLink(t)
	response := server.post(link, "owner", chosenPassword)
	if response.status != http.StatusSeeOther {
		t.Fatalf("status = %d; want 303", response.status)
	}
	cookie := response.cookie
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	if err := server.store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	entries, err := os.ReadDir(server.dataDir)
	if err != nil {
		t.Fatalf("read data directory: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(server.dataDir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		for name, secret := range map[string]string{"password": chosenPassword, "session token": cookie.Value} {
			if bytes.Contains(content, []byte(secret)) {
				t.Errorf("%s holds the %s in clear", entry.Name(), name)
			}
		}
	}
}

func TestARefusedFormKeepsTheLinkUsableAndSaysWhy(t *testing.T) {
	cases := []struct {
		name, username, password, want string
	}{
		{"no username", "   ", chosenPassword, "Pick a username."},
		{"long username", strings.Repeat("a", 151), chosenPassword, "The username can be at most 150 characters long."},
		{"short password", "owner", "seven77", "The password needs at least 8 characters."},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := newSetupServer(t)
			link := server.issueLink(t)

			response := server.post(link, testCase.username, testCase.password)

			body := response.body
			if response.status != http.StatusUnprocessableEntity || !strings.Contains(body, testCase.want) {
				t.Fatalf("status = %d, body = %q; want 422 and %q", response.status, body, testCase.want)
			}
			if strings.Contains(body, testCase.password) {
				t.Fatalf("the page echoes the password: %q", body)
			}
			if server.accountExists(t) {
				t.Fatal("a refused form created an account")
			}
			if retried := server.post(link, "owner", chosenPassword); retried.status != http.StatusSeeOther {
				t.Fatalf("retry: status = %d; want 303", retried.status)
			}
		})
	}
}

func TestTheSetupPageIsNeverCachedAndNamesItsAddressToNoOtherHost(t *testing.T) {
	server := newSetupServer(t)
	recorder := httptest.NewRecorder()

	server.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, server.issueLink(t), http.NoBody))

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q; want no-store", got)
	}
	if got := recorder.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q; want same-origin", got)
	}
}

func TestAForeignOriginCannotPostTheForm(t *testing.T) {
	server := newSetupServer(t)
	form := url.Values{"username": {"owner"}, "password": {chosenPassword}}
	request := httptest.NewRequest(http.MethodPost, server.issueLink(t), strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", "https://foreign.example")
	recorder := httptest.NewRecorder()

	server.handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden || server.accountExists(t) {
		t.Fatalf("status = %d, account exists = %v; want 403 and no account", recorder.Code, server.accountExists(t))
	}
}
