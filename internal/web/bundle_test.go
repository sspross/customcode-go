package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/web"
)

const fixtureViteManifest = `{
  "../node_modules/terminal/_external.js": {
    "file": "_external-CCCC3333.js",
    "src": "../node_modules/terminal/_external.js",
    "isDynamicEntry": true
  },
  "main.tsx": {
    "file": "main-AAAA1111.js",
    "src": "main.tsx",
    "isEntry": true,
    "dynamicImports": ["spa/workspace/config-dir-code.tsx"],
    "css": ["main-BBBB2222.css"],
    "assets": ["terminal-EEEE5555.wasm"]
  },
  "spa/workspace/config-dir-code.tsx": {
    "file": "config-dir-code-DDDD4444.js",
    "src": "spa/workspace/config-dir-code.tsx",
    "isDynamicEntry": true,
    "imports": ["main.tsx"]
  }
}`

func fixtureBuild() fstest.MapFS {
	return fstest.MapFS{
		"manifest.json":               {Data: []byte(fixtureViteManifest)},
		"main-AAAA1111.js":            {Data: []byte("console.log('main');")},
		"main-BBBB2222.css":           {Data: []byte("body{margin:0}")},
		"_external-CCCC3333.js":       {Data: []byte("")},
		"config-dir-code-DDDD4444.js": {Data: []byte("console.log('editor');")},
		"terminal-EEEE5555.wasm":      {Data: []byte("\x00asm")},
		"manifest.webmanifest":        {Data: []byte(`{"name":"customcode"}`)},
		"icons/favicon.svg":           {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
		"icons/icon-192.png":          {Data: []byte("\x89PNG")},
	}
}

func loadFixture(t *testing.T) *web.Bundle {
	t.Helper()
	bundle, err := web.Load(fixtureBuild())
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func get(t *testing.T, handler http.Handler, path string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	for index := 0; index+1 < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestAFileNamedByTheViteManifestIsServedAsImmutableWithItsContentType(t *testing.T) {
	bundle := loadFixture(t)

	for path, want := range map[string]struct{ contentType, body string }{
		"/static/main-AAAA1111.js":            {"text/javascript; charset=utf-8", "console.log('main');"},
		"/static/main-BBBB2222.css":           {"text/css; charset=utf-8", "body{margin:0}"},
		"/static/config-dir-code-DDDD4444.js": {"text/javascript; charset=utf-8", "console.log('editor');"},
		"/static/_external-CCCC3333.js":       {"text/javascript; charset=utf-8", ""},
		"/static/terminal-EEEE5555.wasm":      {"application/wasm", "\x00asm"},
	} {
		response := get(t, bundle, path)
		if response.Code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, response.Code)
			continue
		}
		if got := response.Header().Get("Content-Type"); got != want.contentType {
			t.Errorf("%s: Content-Type %q, want %q", path, got, want.contentType)
		}
		if got := response.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("%s: Cache-Control %q, want a year and immutable", path, got)
		}
		if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options %q, want nosniff", path, got)
		}
		if response.Body.String() != want.body {
			t.Errorf("%s: body %q, want %q", path, response.Body.String(), want.body)
		}
	}
}

func TestAFileWithoutAHashInItsNameIsRevalidatedOnEveryLoad(t *testing.T) {
	bundle := loadFixture(t)

	for path, wantContentType := range map[string]string{
		"/static/manifest.webmanifest": "application/manifest+json",
		"/static/icons/favicon.svg":    "image/svg+xml",
		"/static/icons/icon-192.png":   "image/png",
	} {
		first := get(t, bundle, path)
		if first.Code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, first.Code)
			continue
		}
		if got := first.Header().Get("Content-Type"); got != wantContentType {
			t.Errorf("%s: Content-Type %q, want %q", path, got, wantContentType)
		}
		if got := first.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: Cache-Control %q, want no-cache", path, got)
		}
		entityTag := first.Header().Get("ETag")
		if entityTag == "" {
			t.Errorf("%s: no ETag", path)
			continue
		}
		second := get(t, bundle, path, "If-None-Match", entityTag)
		if second.Code != http.StatusNotModified || second.Body.Len() != 0 {
			t.Errorf("%s with its ETag: status %d and %d body bytes, want 304 and none", path, second.Code, second.Body.Len())
		}
	}
}

func TestOnlyTheFilesOfTheBuildAreServed(t *testing.T) {
	bundle := loadFixture(t)

	for _, path := range []string{
		"/static/",
		"/static/icons",
		"/static/icons/",
		"/static/manifest.json",
		"/static/no-such-file.js",
		"/static/../base.html",
		"/static/icons/../manifest.json",
		"/other/main-AAAA1111.js",
	} {
		request := httptest.NewRequest(http.MethodGet, "/static/", nil)
		request.URL.Path = path
		recorder := httptest.NewRecorder()
		bundle.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, recorder.Code)
		}
	}
}

func TestTheBundleNamesTheEntryScriptAndItsStylesheetsUnderTheStaticPath(t *testing.T) {
	bundle := loadFixture(t)

	if !bundle.IsBuilt() {
		t.Error("a loaded build reports itself as not built")
	}
	if want := []string{"/static/main-AAAA1111.js"}; !slices.Equal(bundle.Scripts(), want) {
		t.Errorf("scripts %q, want %q", bundle.Scripts(), want)
	}
	if want := []string{"/static/main-BBBB2222.css"}; !slices.Equal(bundle.Stylesheets(), want) {
		t.Errorf("stylesheets %q, want %q", bundle.Stylesheets(), want)
	}
}

func TestTheAppPageCarriesTheHeadTheMountNodeAndTheBundleTags(t *testing.T) {
	response := get(t, loadFixture(t).AppPage(), "/")

	if response.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", response.Code)
	}
	if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type %q", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q, want no-cache", got)
	}
	page := response.Body.String()
	for _, want := range []string{
		`<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover, interactive-widget=resizes-content" />`,
		`<meta name="theme-color" media="(prefers-color-scheme: light)" content="#eceff3" />`,
		`<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#0b0d10" />`,
		`<meta name="color-scheme" content="light dark" />`,
		`<meta name="apple-mobile-web-app-capable" content="yes" />`,
		`<link rel="manifest" href="/static/manifest.webmanifest" />`,
		`<link rel="icon" type="image/svg+xml" href="/static/icons/favicon.svg" />`,
		`<link rel="apple-touch-icon" sizes="180x180" href="/static/icons/apple-touch-icon-180.png" />`,
		`localStorage.getItem("customcode.theme")`,
		`<link rel="stylesheet" href="/static/main-BBBB2222.css" />`,
		`<script type="module" src="/static/main-AAAA1111.js"></script>`,
		`<body class="antialiased">`,
		`<div id="app"></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the app page lacks %s", want)
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(page), " "), "<title> customcode </title>") {
		t.Errorf("the app page is not titled customcode:\n%s", page)
	}
	for _, foreign := range []string{"http://", "https://", `="//`} {
		if strings.Contains(page, foreign) {
			t.Errorf("the app page names another host (%s)", foreign)
		}
	}
	if strings.Contains(page, "{{") || strings.Contains(page, "viewport-fit=cover lets") {
		t.Error("the app page leaks template source")
	}
}

func TestABinaryBuiltWithoutTheSPASaysSoOnTheAppPageAndServesNoStaticFile(t *testing.T) {
	assertBehavesAsUnbuilt(t, web.Unbuilt())
}

func TestAMissingBundleBehavesAsAnUnbuiltOne(t *testing.T) {
	assertBehavesAsUnbuilt(t, nil)
}

func assertBehavesAsUnbuilt(t *testing.T, bundle *web.Bundle) {
	t.Helper()
	if bundle.IsBuilt() {
		t.Error("the unbuilt bundle reports itself as built")
	}
	if len(bundle.Scripts()) != 0 || len(bundle.Stylesheets()) != 0 {
		t.Errorf("the unbuilt bundle names scripts %q and stylesheets %q", bundle.Scripts(), bundle.Stylesheets())
	}
	page := get(t, bundle.AppPage(), "/")
	if page.Code != http.StatusServiceUnavailable {
		t.Errorf("app page status %d, want 503", page.Code)
	}
	if !strings.Contains(page.Body.String(), "make build") {
		t.Errorf("the app page does not name make build: %q", page.Body.String())
	}
	if static := get(t, bundle, "/static/manifest.webmanifest"); static.Code != http.StatusNotFound {
		t.Errorf("static file status %d, want 404", static.Code)
	}
}

func TestGoTestRunsAgainstTheUnbuiltBundle(t *testing.T) {
	bundle, err := web.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if bundle.IsBuilt() {
		t.Error("a build without the spa tag embeds a SPA")
	}
}

func TestABuildWhoseManifestIsBrokenIsRefused(t *testing.T) {
	withoutManifest := fixtureBuild()
	delete(withoutManifest, "manifest.json")
	withoutEntry := fixtureBuild()
	withoutEntry["manifest.json"] = &fstest.MapFile{Data: []byte(`{}`)}
	withoutNamedFile := fixtureBuild()
	delete(withoutNamedFile, "main-BBBB2222.css")
	notJSON := fixtureBuild()
	notJSON["manifest.json"] = &fstest.MapFile{Data: []byte(`<html>`)}

	for name, build := range map[string]fstest.MapFS{
		"no manifest":                      withoutManifest,
		"no main.tsx entry":                withoutEntry,
		"a named file is not in the build": withoutNamedFile,
		"manifest is not JSON":             notJSON,
	} {
		if _, err := web.Load(build); err == nil {
			t.Errorf("%s: loaded without an error", name)
		}
	}
}

func TestAPageBuiltOnTheBaseLinksTheStylesheetButNotTheScript(t *testing.T) {
	page := loadFixture(t).MustPage(`{{define "title"}}Log in · customcode{{end}}{{define "body"}}<p>{{.}}</p>{{end}}`)

	var rendered strings.Builder
	if err := page.Execute(&rendered, "<hello>"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Log in · customcode",
		`<link rel="stylesheet" href="/static/main-BBBB2222.css" />`,
		`<p>&lt;hello&gt;</p>`,
		`localStorage.getItem("customcode.theme")`,
	} {
		if !strings.Contains(rendered.String(), want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(rendered.String(), "main-AAAA1111.js") {
		t.Error("the page loads the SPA script")
	}
}

func TestTheWebManifestNamesNoNetworkProduct(t *testing.T) {
	manifest, err := os.ReadFile("../../web/public/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	lowered := strings.ToLower(string(manifest))
	for _, product := range []string{"tailnet", "tailscale", "wireguard", "zerotier", "netbird", "headscale", "cloudflare", "vpn"} {
		if strings.Contains(lowered, product) {
			t.Errorf("web/public/manifest.webmanifest names %q", product)
		}
	}
	if !strings.Contains(string(manifest), `"name": "customcode"`) {
		t.Error("web/public/manifest.webmanifest is not the customcode manifest")
	}
}
