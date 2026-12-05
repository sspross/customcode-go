package repocheck_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/repocheck"
)

func thirdPartyFindingsOf(t *testing.T, files map[string]string) []string {
	t.Helper()
	bundle := fstest.MapFS{}
	for path, content := range files {
		bundle[path] = &fstest.MapFile{Data: []byte(content)}
	}
	findings, err := repocheck.ThirdPartyRequestFindings(bundle)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func assertThirdPartyFindings(t *testing.T, files map[string]string, expected []string) {
	t.Helper()
	findings := thirdPartyFindingsOf(t, files)
	if len(findings) == 0 && len(expected) == 0 {
		return
	}
	if !reflect.DeepEqual(findings, expected) {
		t.Fatalf("findings:\n%q\nexpected:\n%q", findings, expected)
	}
}

func TestAStylesheetThatImportsACDNFontIsAThirdPartyRequest(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.css": `@import "https://fonts.example/css2?family=Inter";body{margin:0}`,
	}, []string{
		"main-abc.css: https://fonts.example/css2?family=Inter: a stylesheet holds no links, the browser loads every URL in it",
	})
}

func TestAFontFaceLoadedFromAnotherHostIsAThirdPartyRequest(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.css": `@font-face{font-family:Inter;src:url(https://cdn.example/inter.woff2) format("woff2")}`,
	}, []string{
		"main-abc.css: https://cdn.example/inter.woff2: a stylesheet holds no links, the browser loads every URL in it",
	})
}

func TestAProtocolRelativeURLInAStylesheetIsAThirdPartyRequest(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.css": `@font-face{font-family:Inter;src:url("//cdn.example/inter.woff2")}`,
	}, []string{
		"main-abc.css: //cdn.example/inter.woff2: a stylesheet holds no links, the browser loads every URL in it",
	})
}

func TestAStylesheetWithOwnAssetsALicenceCommentAndAnInlineImagePasses(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.css": `/*! tailwindcss v4.3.5 | MIT License | https://tailwindcss.com */` +
			`@font-face{font-family:Own;src:url(/static/own-abc.woff2)}` +
			`.caret{background:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'%3E%3C/svg%3E")}`,
	}, nil)
}

const (
	loadedByAScript = "a script hands this URL to a loader, so the browser requests it whatever the host"
	notAListedLink  = "a script holds this URL and it is not listed in URLsTheBrowserNeverLoads; list it there only when the user clicks or copies it and the page never loads it"
)

func TestAScriptThatFetchesFromAnotherHostIsAThirdPartyRequest(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.js": "let a=await fetch(`https://telemetry.example/v1`);new WebSocket(\"wss://relay.example/ws\");import(\"https://cdn.example/chunk.js\")",
	}, []string{
		"main-abc.js: https://cdn.example/chunk.js: " + loadedByAScript,
		"main-abc.js: https://telemetry.example/v1: " + loadedByAScript,
		"main-abc.js: wss://relay.example/ws: " + loadedByAScript,
	})
}

func TestAListedLinkHandedToALoaderIsStillAThirdPartyRequest(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.js": "fetch(`https://github.com/sspross/customcode-go/releases`);e.src=\"https://cli.github.com/logo.png\";n.open(\"GET\",\"https://claude.ai/install.sh\")",
	}, []string{
		"main-abc.js: https://claude.ai/install.sh: " + loadedByAScript,
		"main-abc.js: https://cli.github.com/logo.png: " + loadedByAScript,
		"main-abc.js: https://github.com/sspross/customcode-go/releases: " + loadedByAScript,
	})
}

func TestAScriptHoldingAURLThatIsNoListedLinkIsAFinding(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.js": "var f=`https://fonts.example/css2?family=Inter`,g=\"//cdn.example/inter.woff2\";document.head.append(link(f,g))",
	}, []string{
		"main-abc.js: //cdn.example/inter.woff2: " + notAListedLink,
		"main-abc.js: https://fonts.example/css2?family=Inter: " + notAListedLink,
	})
}

func TestLinksTheUserClicksAndCommandsTheUserCopiesPass(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.js": "jsx(`a`,{href:`https://github.com/sspross/customcode-go/releases`,target:`_blank`});" +
			"function r(e){let t=`https://github.com/${e}`;return{repo:t,pulls:`${t}/pulls`}}" +
			"jsx(`a`,{href:`https://cli.github.com`});" +
			"var c={command:`curl -fsSL https://claude.ai/install.sh | bash`};" +
			"el.setAttributeNS(`http://www.w3.org/2000/svg`,`d`,p);" +
			"if(/^(https?:\\/\\/|mailto:)/.test(r))r=`https://`+r",
	}, nil)
}

func TestAPageMayNameAnotherHostOnlyInAnAnchor(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"login.html": `<a class="link" href="https://github.com/sspross/customcode-go">source</a>` +
			`<svg xmlns="http://www.w3.org/2000/svg"></svg>` +
			`<link rel="stylesheet" href="https://fonts.example/inter.css">` +
			`<script src=//cdn.example/app.js></script>`,
	}, []string{
		"login.html: //cdn.example/app.js: a page may name another host only in the href of an anchor",
		"login.html: https://fonts.example/inter.css: a page may name another host only in the href of an anchor",
	})
}

func TestImagesAndManifestsNameNoOtherHost(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"icons/favicon.svg":    `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><image href="https://cdn.example/logo.png"/></svg>`,
		"icons/icon-192.png":   "\x89PNG https://ns.example/xap/1.0/",
		"manifest.webmanifest": `{"start_url":"/","icons":[{"src":"https://cdn.example/icon.png"}]}`,
	}, []string{
		"icons/favicon.svg: https://cdn.example/logo.png: an image holds no links the page shows, the browser loads every URL in it",
		"manifest.webmanifest: https://cdn.example/icon.png: a manifest names only files of this server",
	})
}

func TestAFileOfAnUnknownTypeIsAFinding(t *testing.T) {
	assertThirdPartyFindings(t, map[string]string{
		"main-abc.js.map": `{"sources":[]}`,
	}, []string{
		"main-abc.js.map: this check does not know the file type, so it cannot say what the browser loads from it",
	})
}

func builtBundle(t *testing.T, directory string) fs.FS {
	t.Helper()
	if output, err := makeTarget(t, directory, "web.build"); err != nil {
		t.Fatalf("make web.build: %v\n%s", err, output)
	}
	return os.DirFS(filepath.Join(directory, "internal", "web", "dist"))
}

func TestBuildingTheSPAAgainLeavesAnUnchangedBundleInPlace(t *testing.T) {
	root := repositoryRoot(t)
	manifest := filepath.Join(root, "internal", "web", "dist", "manifest.json")
	builtBundle(t, root)
	before, err := os.Stat(manifest)
	if err != nil {
		t.Fatal(err)
	}

	builtBundle(t, root)

	after, err := os.Stat(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("a build that changed nothing replaced the bundle a compile with the spa tag may be reading")
	}
}

func TestTheBuiltSPAMakesNoThirdPartyRequest(t *testing.T) {
	findings, err := repocheck.ThirdPartyRequestFindings(builtBundle(t, repositoryRoot(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
}

func TestTheServerRenderedPagesMakeNoThirdPartyRequest(t *testing.T) {
	root := repositoryRoot(t)
	tracked, err := repocheck.TrackedFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	pages := fstest.MapFS{}
	for _, file := range tracked {
		if !strings.HasPrefix(file, "internal/") || !strings.HasSuffix(file, ".html") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		pages[file] = &fstest.MapFile{Data: content}
	}
	if len(pages) < 4 {
		t.Fatalf("found %d server-rendered pages, expected the base, app, login and setup pages at least", len(pages))
	}
	findings, err := repocheck.ThirdPartyRequestFindings(pages)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
}

func copyWithInstalledPackages(t *testing.T) string {
	t.Helper()
	directory := repositoryCopy(t)
	installed := filepath.Join(repositoryRoot(t), "web", "node_modules")
	if _, err := os.Stat(installed); err == nil {
		if err := os.Symlink(installed, filepath.Join(directory, "web", "node_modules")); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func appendTo(t *testing.T, directory, file, addition string) {
	t.Helper()
	target := filepath.Join(directory, filepath.FromSlash(file))
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, append(content, []byte(addition)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestACDNFontAddedToTheSPAFailsTheCheckOnTheBuiltBundle(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the SPA in a copy of the repository")
	}
	directory := copyWithInstalledPackages(t)
	appendTo(t, directory, "web/src/spa/index.css", "\n@font-face {\n  font-family: \"Planted\";\n  src: url(\"https://fonts.example/planted.woff2\") format(\"woff2\");\n}\n")
	findings, err := repocheck.ThirdPartyRequestFindings(builtBundle(t, directory))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !strings.HasSuffix(findings[0], ".css: https://fonts.example/planted.woff2: a stylesheet holds no links, the browser loads every URL in it") {
		t.Fatalf("findings: %q", findings)
	}
}

func TestAFontStylesheetLoadedByAScriptOfTheSPAFailsTheCheckOnTheBuiltBundle(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the SPA in a copy of the repository")
	}
	directory := copyWithInstalledPackages(t)
	appendTo(t, directory, "web/src/main.tsx", "\nconst plantedFont = document.createElement(\"link\");\nplantedFont.rel = \"stylesheet\";\nplantedFont.href = \"https://fonts.example/css2?family=Planted\";\ndocument.head.append(plantedFont);\n")
	findings, err := repocheck.ThirdPartyRequestFindings(builtBundle(t, directory))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || !strings.HasSuffix(findings[0], ".js: https://fonts.example/css2?family=Planted: "+notAListedLink) {
		t.Fatalf("findings: %q", findings)
	}
}
