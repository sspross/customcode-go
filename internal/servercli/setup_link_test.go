package servercli_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/account"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/waittest"
)

var (
	setupLinkOutput  = regexp.MustCompile(`^(\S+)/accounts/setup/([A-Za-z0-9_-]{43})\n$`)
	servedSetupLink  = regexp.MustCompile(`(?m)^setup link: (\S+)$`)
	noRedirectClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

func printedSetupLink(t *testing.T, args ...string) (base, path string) {
	t.Helper()
	exitCode, stdout, stderr := runServer(t, append([]string{"setup-link"}, args...)...)
	if exitCode != 0 {
		t.Fatalf("setup-link: exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	match := setupLinkOutput.FindStringSubmatch(stdout)
	if match == nil {
		t.Fatalf("stdout = %q; want one line <url>/accounts/setup/<token>", stdout)
	}
	return match[1], "/accounts/setup/" + match[2]
}

func getStatus(t *testing.T, running runningServer, path string) int {
	t.Helper()
	response, err := http.Get("http://" + running.boundAddress + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

type accountCreation struct {
	status      int
	location    string
	cookieNames []string
}

func createAccountOver(t *testing.T, running runningServer, path string) accountCreation {
	t.Helper()
	response, err := noRedirectClient.PostForm("http://"+running.boundAddress+path,
		url.Values{"username": {"owner"}, "password": {"correct horse battery staple"}})
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	_ = response.Body.Close()
	created := accountCreation{status: response.StatusCode, location: response.Header.Get("Location")}
	for _, cookie := range response.Cookies() {
		created.cookieNames = append(created.cookieNames, cookie.Name)
	}
	return created
}

func servedLinkPath(t *testing.T, running runningServer) string {
	t.Helper()
	var match []string
	printed := waittest.HoldsWithin(waitSeconds*time.Second, func() bool {
		match = servedSetupLink.FindStringSubmatch(running.stdout.String())
		return match != nil
	})
	if printed {
		if !strings.HasPrefix(match[1], running.url+"/accounts/setup/") {
			t.Fatalf("served setup link %q is not under the URL %s", match[1], running.url)
		}
		return strings.TrimPrefix(match[1], running.url)
	}
	t.Fatalf("serve printed no setup link, stdout = %q", running.stdout.String())
	return ""
}

func TestSetupLinkPrintsALinkBuiltFromTheURLSetting(t *testing.T) {
	dataDir := withoutNetworkSettings(t)

	if base, _ := printedSetupLink(t, "--data-dir", dataDir); base != "http://localhost:8000" {
		t.Errorf("with no URL setting: base = %q; want http://localhost:8000", base)
	}
	if base, _ := printedSetupLink(t, "--data-dir", dataDir, "--port", "9000"); base != "http://localhost:9000" {
		t.Errorf("with a port: base = %q; want http://localhost:9000", base)
	}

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
	if base, _ := printedSetupLink(t, "--data-dir", dataDir); base != "https://stored.example" {
		t.Errorf("with a stored URL: base = %q; want https://stored.example", base)
	}

	t.Setenv("CUSTOMCODE_URL", "https://customcode.example.com/")
	if base, _ := printedSetupLink(t, "--data-dir", dataDir); base != "https://customcode.example.com" {
		t.Errorf("with the environment: base = %q; want https://customcode.example.com", base)
	}
}

func TestSetupLinkNeedsADataDirectory(t *testing.T) {
	withoutNetworkSettings(t)

	exitCode, stdout, stderr := runServer(t, "setup-link")

	if exitCode != 2 || stdout != "" || !strings.Contains(stderr, "no data directory given") {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 2 and the data directory message", exitCode, stdout, stderr)
	}
}

func TestSetupLinkRunBesideTheServerLeavesOnlyTheNewestLinkWorking(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")
	fromServerLog := servedLinkPath(t, running)

	_, first := printedSetupLink(t, "--data-dir", dataDir)
	_, second := printedSetupLink(t, "--data-dir", dataDir)

	for name, path := range map[string]string{"the server log's link": fromServerLog, "the first link": first} {
		if status := getStatus(t, running, path); status != 404 {
			t.Errorf("%s: status = %d; want 404", name, status)
		}
	}
	if status := getStatus(t, running, second); status != 200 {
		t.Fatalf("the second link: status = %d; want 200", status)
	}

	created := createAccountOver(t, running, second)
	if created.status != 303 || created.location != "/" {
		t.Fatalf("create account: status = %d, Location = %q; want 303 to /", created.status, created.location)
	}
	if len(created.cookieNames) != 1 || created.cookieNames[0] != "sessionid" {
		t.Fatalf("cookies = %v; want the session cookie", created.cookieNames)
	}
	if status := getStatus(t, running, second); status != 404 {
		t.Fatalf("the used link: status = %d; want 404", status)
	}
}

func TestServeWithNoAccountPrintsASetupLinkThatOpensTheForm(t *testing.T) {
	dataDir := withoutNetworkSettings(t)

	running := startServer(t, "--data-dir", dataDir, "--port", "0")

	if status := getStatus(t, running, servedLinkPath(t, running)); status != 200 {
		t.Fatalf("the served link: status = %d; want 200", status)
	}
}

func TestOnceAnAccountExistsNeitherServeNorSetupLinkHandsOutALink(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	first := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, first, servedLinkPath(t, first)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}
	first.stop()
	if exitCode := <-first.exitCode; exitCode != 0 {
		t.Fatalf("serve: exit code = %d; want 0", exitCode)
	}

	second := startServer(t, "--data-dir", dataDir, "--port", "0")
	if status := getStatus(t, second, "/healthz"); status != 200 {
		t.Fatalf("health: status = %d; want 200", status)
	}
	if printed := second.stdout.String(); strings.Contains(printed, "setup link") {
		t.Fatalf("serve with an account printed a setup link: %q", printed)
	}

	exitCode, stdout, stderr := runServer(t, "setup-link", "--data-dir", dataDir)
	if exitCode != 1 || stdout != "" || stderr != "customcode setup-link: an account exists already\n" {
		t.Fatalf("exit code = %d, stdout = %q, stderr = %q; want 1 and the refusal", exitCode, stdout, stderr)
	}
}

func TestNeitherCommandPrintsThePassword(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	running := startServer(t, "--data-dir", dataDir, "--port", "0")
	if created := createAccountOver(t, running, servedLinkPath(t, running)); created.status != 303 {
		t.Fatalf("create account: status = %d; want 303", created.status)
	}
	running.stop()
	<-running.exitCode

	for name, output := range map[string]string{"stdout": running.stdout.String(), "stderr": running.stderr.String()} {
		if strings.Contains(output, "correct horse battery staple") {
			t.Errorf("serve wrote the password to %s: %q", name, output)
		}
	}
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = opened.Close() }()
	if exists, err := account.Exists(context.Background(), opened); err != nil || !exists {
		t.Fatalf("account exists = %v (%v); want true", exists, err)
	}
}

func TestServePrintsTheSameStillValidLinkOnEveryStartUntilSetupLinkReplacesIt(t *testing.T) {
	dataDir := withoutNetworkSettings(t)
	first := startServer(t, "--data-dir", dataDir, "--port", "0")
	beforeRestart := servedLinkPath(t, first)
	first.stop()
	<-first.exitCode

	second := startServer(t, "--data-dir", dataDir, "--port", "0")
	afterRestart := servedLinkPath(t, second)
	if afterRestart != beforeRestart {
		t.Fatalf("link after a restart = %q; want the one printed before, %q", afterRestart, beforeRestart)
	}
	if status := getStatus(t, second, beforeRestart); status != 200 {
		t.Fatalf("the link printed before the restart: status = %d; want 200", status)
	}
	second.stop()
	<-second.exitCode

	_, replacement := printedSetupLink(t, "--data-dir", dataDir)
	third := startServer(t, "--data-dir", dataDir, "--port", "0")
	if afterReplacement := servedLinkPath(t, third); afterReplacement != replacement {
		t.Fatalf("link after setup-link = %q; want the replacement %q", afterReplacement, replacement)
	}
	if status := getStatus(t, third, beforeRestart); status != 404 {
		t.Fatalf("the replaced link: status = %d; want 404", status)
	}
}
