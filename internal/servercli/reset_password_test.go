package servercli_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type loginAttempt struct {
	status  int
	cookies []*http.Cookie
}

func (a loginAttempt) csrfToken() string {
	for _, cookie := range a.cookies {
		if cookie.Name == "csrftoken" {
			return cookie.Value
		}
	}
	return ""
}

func logInOver(t *testing.T, running runningServer, username, password string) loginAttempt {
	t.Helper()
	response, err := noRedirectClient.PostForm("http://"+running.boundAddress+"/accounts/login/",
		url.Values{"username": {username}, "password": {password}, "next": {"/"}})
	if err != nil {
		t.Fatalf("log in: %v", err)
	}
	_ = response.Body.Close()
	return loginAttempt{status: response.StatusCode, cookies: response.Cookies()}
}

func printedResetLink(t *testing.T, args ...string) (base, path string) {
	t.Helper()
	exitCode, stdout, stderr := runServer(t, append([]string{"reset-password"}, args...)...)
	if exitCode != 0 {
		t.Fatalf("reset-password: exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	match := setupLinkOutput.FindStringSubmatch(stdout)
	if match == nil {
		t.Fatalf("stdout = %q; want one line <url>/accounts/setup/<token>", stdout)
	}
	return match[1], "/accounts/setup/" + match[2]
}

func replaceCredentialsOver(t *testing.T, running runningServer, path string) accountCreation {
	t.Helper()
	response, err := noRedirectClient.PostForm("http://"+running.boundAddress+path,
		url.Values{"username": {"keeper"}, "password": {"a brand new long password"}})
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	_ = response.Body.Close()
	replaced := accountCreation{status: response.StatusCode, location: response.Header.Get("Location")}
	for _, cookie := range response.Cookies() {
		replaced.cookieNames = append(replaced.cookieNames, cookie.Name)
	}
	return replaced
}

func assertOnlyTheNewCredentialsLogIn(t *testing.T, running runningServer) {
	t.Helper()
	if old := logInOver(t, running, "owner", "correct horse battery staple"); old.status != 200 || len(old.cookies) != 0 {
		t.Fatalf("the old credentials: status = %d, cookies = %v; want the form again and no cookie", old.status, old.cookies)
	}
	if mixed := logInOver(t, running, "keeper", "correct horse battery staple"); mixed.status != 200 || len(mixed.cookies) != 0 {
		t.Fatalf("the new username with the old password: status = %d, cookies = %v; want the form again and no cookie",
			mixed.status, mixed.cookies)
	}
	fresh := logInOver(t, running, "keeper", "a brand new long password")
	if fresh.status != 303 {
		t.Fatalf("the new credentials: status = %d; want 303", fresh.status)
	}
	if status := privateWriteStatus(t, running, fresh.cookies, fresh.csrfToken()); status != 204 {
		t.Fatalf("a session of the new credentials: status = %d; want 204", status)
	}
}

func TestResetPasswordBesideARunningServerLocksNobodyOutUntilTheLinkIsUsed(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, running, servedLinkPath(t, running)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}
	before := logInOver(t, running, "owner", "correct horse battery staple")
	if before.status != 303 {
		t.Fatalf("log in before the reset: status = %d; want 303", before.status)
	}

	base, link := printedResetLink(t, "--data-dir", dataDir, "--url", "https://customcode.example.com")

	if base != "https://customcode.example.com" {
		t.Errorf("base = %q; want https://customcode.example.com", base)
	}
	if status := privateWriteStatus(t, running, before.cookies, before.csrfToken()); status != 204 {
		t.Fatalf("the earlier session after the command alone: status = %d; want 204", status)
	}
	if again := logInOver(t, running, "owner", "correct horse battery staple"); again.status != 303 {
		t.Fatalf("the old password after the command alone: status = %d; want 303", again.status)
	}
	if status := getStatus(t, running, link); status != 200 {
		t.Fatalf("the reset link: status = %d; want 200", status)
	}

	replaced := replaceCredentialsOver(t, running, link)

	if replaced.status != 303 || replaced.location != "/" {
		t.Fatalf("use the link: status = %d, Location = %q; want 303 to /", replaced.status, replaced.location)
	}
	if len(replaced.cookieNames) != 1 || replaced.cookieNames[0] != "sessionid" {
		t.Fatalf("cookies = %v; want the session cookie", replaced.cookieNames)
	}
	if status := privateWriteStatus(t, running, before.cookies, before.csrfToken()); status != 401 {
		t.Fatalf("the earlier session after the link was used: status = %d; want 401", status)
	}
	assertOnlyTheNewCredentialsLogIn(t, running)
	if status := getStatus(t, running, link); status != 404 {
		t.Fatalf("the used link: status = %d; want 404", status)
	}
	if replayed := replaceCredentialsOver(t, running, link); replayed.status != 404 {
		t.Fatalf("the used link posted again: status = %d; want 404", replayed.status)
	}
}

func TestResetPasswordWhileTheServerIsStoppedTakesEffectOnTheNextStart(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	first := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, first, servedLinkPath(t, first)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}
	before := logInOver(t, first, "owner", "correct horse battery staple")
	first.stop()
	if exitCode := <-first.exitCode; exitCode != 0 {
		t.Fatalf("serve: exit code = %d; want 0", exitCode)
	}

	base, link := printedResetLink(t, "--data-dir", dataDir)

	if base != "http://localhost:8000" {
		t.Errorf("base = %q; want http://localhost:8000", base)
	}
	second := startServer(t, "--data-dir", dataDir, "--port", "0")
	if printed := second.stdout.String(); strings.Contains(printed, "setup link") {
		t.Fatalf("serve with an account printed a setup link: %q", printed)
	}
	if status := privateWriteStatus(t, second, before.cookies, before.csrfToken()); status != 204 {
		t.Fatalf("the earlier session before the link is used: status = %d; want 204", status)
	}
	if replaced := replaceCredentialsOver(t, second, link); replaced.status != 303 {
		t.Fatalf("use the link: status = %d; want 303", replaced.status)
	}
	if status := privateWriteStatus(t, second, before.cookies, before.csrfToken()); status != 401 {
		t.Fatalf("the earlier session after the link was used: status = %d; want 401", status)
	}
	assertOnlyTheNewCredentialsLogIn(t, second)
}

func TestASecondResetPasswordInvalidatesTheFirstLink(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, running, servedLinkPath(t, running)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}

	_, first := printedResetLink(t, "--data-dir", dataDir)
	_, second := printedResetLink(t, "--data-dir", dataDir)

	if status := getStatus(t, running, first); status != 404 {
		t.Errorf("the first link: status = %d; want 404", status)
	}
	if status := getStatus(t, running, second); status != 200 {
		t.Errorf("the second link: status = %d; want 200", status)
	}
}

func TestResetPasswordWithNoAccountIsRefusedAndNamesSetupLink(t *testing.T) {
	dataDir := withoutNetworkSettings(t)

	exitCode, stdout, stderr := runServer(t, "reset-password", "--data-dir", dataDir)

	want := "customcode reset-password: no account exists yet, run customcode setup-link\n"
	if exitCode != 1 || stdout != "" || stderr != want {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 1 and %q", exitCode, stdout, stderr, want)
	}
}

func TestResetPasswordNeedsADataDirectory(t *testing.T) {
	withoutNetworkSettings(t)

	exitCode, stdout, stderr := runServer(t, "reset-password")

	if exitCode != 2 || stdout != "" || !strings.Contains(stderr, "no data directory given") {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 2 and the data directory message", exitCode, stdout, stderr)
	}
}
