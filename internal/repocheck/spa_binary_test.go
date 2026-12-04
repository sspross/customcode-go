package repocheck_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	immutableCaching        = "public, max-age=31536000, immutable"
	configDirEditorSource   = "spa/workspace/config-dir-code.tsx"
	servedBinaryWaitSeconds = 20
)

var (
	servedURLLine       = regexp.MustCompile(`^listening on \S+, URL (\S+)$`)
	servedSetupLinkLine = regexp.MustCompile(`^setup link: (\S+)$`)
	stylesheetLink      = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)" />`)
	moduleScript        = regexp.MustCompile(`<script type="module" src="([^"]+)"></script>`)
	staticReference     = regexp.MustCompile(`(?:href|src)="(/static/[^"]+)"`)
)

type servedBinary struct {
	url       string
	setupLink string
	browser   *http.Client
}

func serveBuiltBinary(t *testing.T) servedBinary {
	t.Helper()
	binDirectory := makeBuild(t)
	command := exec.Command(filepath.Join(binDirectory, "customcode"), "serve", "--data-dir", filepath.Join(t.TempDir(), "data"), "--port", "0")
	command.Env = environmentWithoutServerSettings()
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	served := servedBinary{browser: &http.Client{
		Jar:     jar,
		Timeout: servedBinaryWaitSeconds * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	found := make(chan servedBinary, 1)
	go func() {
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			if match := servedURLLine.FindStringSubmatch(lines.Text()); match != nil {
				served.url = match[1]
			}
			if match := servedSetupLinkLine.FindStringSubmatch(lines.Text()); match != nil {
				served.setupLink = match[1]
				found <- served
			}
		}
	}()
	select {
	case served = <-found:
	case <-time.After(servedBinaryWaitSeconds * time.Second):
		t.Fatal("the built binary printed no setup link")
	}
	if !strings.HasPrefix(served.url, "http://localhost:") {
		t.Fatalf("the built binary serves %s, not a port of this host", served.url)
	}
	return served
}

func environmentWithoutServerSettings() []string {
	var environment []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "CUSTOMCODE_") {
			environment = append(environment, entry)
		}
	}
	return environment
}

type fetched struct {
	status   int
	location string
	headers  http.Header
	body     string
}

func (s servedBinary) get(t *testing.T, path string) fetched {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, s.url+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	return s.send(t, request)
}

func (s servedBinary) send(t *testing.T, request *http.Request) fetched {
	t.Helper()
	response, err := s.browser.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL.Path, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return fetched{status: response.StatusCode, location: response.Header.Get("Location"), headers: response.Header, body: string(body)}
}

func (s servedBinary) createAccount(t *testing.T) {
	t.Helper()
	form := url.Values{"username": {"owner"}, "password": {"correct horse battery staple"}}
	request, err := http.NewRequest(http.MethodPost, s.setupLink, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Origin", s.url)
	created := s.send(t, request)
	if created.status != http.StatusSeeOther || created.location != "/" {
		t.Fatalf("account creation: status %d, Location %q; want 303 to /", created.status, created.location)
	}
}

func onlyMatch(t *testing.T, pattern *regexp.Regexp, page string) string {
	t.Helper()
	matches := pattern.FindAllStringSubmatch(page, -1)
	if len(matches) != 1 {
		t.Fatalf("%d matches of %s, want one, in:\n%s", len(matches), pattern, page)
	}
	return matches[0][1]
}

func assertNamesNoOtherHost(t *testing.T, name, page string) {
	t.Helper()
	for _, foreign := range []string{"http://", "https://", `="//`} {
		if strings.Contains(page, foreign) {
			t.Errorf("the %s page names another host (%s):\n%s", name, foreign, page)
		}
	}
}

type builtChunk struct {
	File           string   `json:"file"`
	IsDynamicEntry bool     `json:"isDynamicEntry"`
	CSS            []string `json:"css"`
	Assets         []string `json:"assets"`
}

func builtViteManifest(t *testing.T) map[string]builtChunk {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(repositoryRoot(t), "internal", "web", "dist", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var chunks map[string]builtChunk
	if err := json.Unmarshal(text, &chunks); err != nil {
		t.Fatal(err)
	}
	return chunks
}

func TestTheBuiltBinaryServesTheSPAItEmbeds(t *testing.T) {
	served := serveBuiltBinary(t)

	loggedOut := served.get(t, "/")
	if loggedOut.status != http.StatusFound || loggedOut.location != "/accounts/login/?next=/" {
		t.Fatalf("logged out, GET /: status %d, Location %q; want 302 to the login page", loggedOut.status, loggedOut.location)
	}

	loginPage := served.get(t, loggedOut.location)
	if loginPage.status != http.StatusOK {
		t.Fatalf("login page: status %d", loginPage.status)
	}
	assertNamesNoOtherHost(t, "login", loginPage.body)
	if moduleScript.MatchString(loginPage.body) {
		t.Error("the login page loads the SPA script")
	}
	stylesheet := onlyMatch(t, stylesheetLink, loginPage.body)
	for _, reference := range staticReference.FindAllStringSubmatch(loginPage.body, -1) {
		if needed := served.get(t, reference[1]); needed.status != http.StatusOK {
			t.Errorf("logged out, %s: status %d, want 200", reference[1], needed.status)
		}
	}
	styles := served.get(t, stylesheet)
	if styles.headers.Get("Content-Type") != "text/css; charset=utf-8" || styles.headers.Get("Cache-Control") != immutableCaching {
		t.Errorf("%s: Content-Type %q, Cache-Control %q", stylesheet, styles.headers.Get("Content-Type"), styles.headers.Get("Cache-Control"))
	}
	for _, class := range []string{".bg-surface", ".text-primary-edge", ".max-w-sm"} {
		if !strings.Contains(styles.body, class) {
			t.Errorf("the stylesheet lacks %s, which the login and setup pages use", class)
		}
	}

	setupPage := served.get(t, strings.TrimPrefix(served.setupLink, served.url))
	if setupPage.status != http.StatusOK || onlyMatch(t, stylesheetLink, setupPage.body) != stylesheet {
		t.Errorf("setup page: status %d, or it links another stylesheet than the login page", setupPage.status)
	}
	assertNamesNoOtherHost(t, "setup", setupPage.body)

	served.createAccount(t)
	appPage := served.get(t, "/")
	if appPage.status != http.StatusOK || !strings.Contains(appPage.body, `<div id="app"></div>`) {
		t.Fatalf("logged in, GET /: status %d, body:\n%s", appPage.status, appPage.body)
	}
	assertNamesNoOtherHost(t, "app", appPage.body)
	if onlyMatch(t, stylesheetLink, appPage.body) != stylesheet {
		t.Error("the app page links another stylesheet than the login page")
	}
	for _, reference := range staticReference.FindAllStringSubmatch(appPage.body, -1) {
		if needed := served.get(t, reference[1]); needed.status != http.StatusOK {
			t.Errorf("%s: status %d, want 200", reference[1], needed.status)
		}
	}
	script := onlyMatch(t, moduleScript, appPage.body)
	mainScript := served.get(t, script)
	if mainScript.status != http.StatusOK || mainScript.headers.Get("Content-Type") != "text/javascript; charset=utf-8" ||
		mainScript.headers.Get("Cache-Control") != immutableCaching {
		t.Errorf("%s: status %d, Content-Type %q, Cache-Control %q", script, mainScript.status,
			mainScript.headers.Get("Content-Type"), mainScript.headers.Get("Cache-Control"))
	}

	chunks := builtViteManifest(t)
	editor, found := chunks[configDirEditorSource]
	if !found || !editor.IsDynamicEntry {
		t.Fatalf("the Vite manifest has no lazy chunk for %s", configDirEditorSource)
	}
	if !strings.Contains(mainScript.body, "import(`./"+editor.File+"`)") {
		t.Errorf("the main script does not import the Config Dir editor as ./%s, beside itself", editor.File)
	}
	for source, chunk := range chunks {
		for _, name := range append(append([]string{chunk.File}, chunk.CSS...), chunk.Assets...) {
			file := served.get(t, "/static/"+name)
			if file.status != http.StatusOK || file.headers.Get("Cache-Control") != immutableCaching {
				t.Errorf("%s of %s: status %d, Cache-Control %q; want 200 and immutable", name, source, file.status, file.headers.Get("Cache-Control"))
			}
		}
	}

	webManifest := served.get(t, "/static/manifest.webmanifest")
	if webManifest.status != http.StatusOK || webManifest.headers.Get("Content-Type") != "application/manifest+json" ||
		webManifest.headers.Get("Cache-Control") != "no-cache" {
		t.Errorf("web manifest: status %d, Content-Type %q, Cache-Control %q", webManifest.status,
			webManifest.headers.Get("Content-Type"), webManifest.headers.Get("Cache-Control"))
	}
	var manifest struct {
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal([]byte(webManifest.body), &manifest); err != nil || len(manifest.Icons) != 4 {
		t.Fatalf("web manifest: %v, %d icons, want 4", err, len(manifest.Icons))
	}
	for _, icon := range manifest.Icons {
		if image := served.get(t, icon.Src); image.status != http.StatusOK {
			t.Errorf("%s: status %d, want 200", icon.Src, image.status)
		}
	}
}
