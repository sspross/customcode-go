package repocheck

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

type URLOutsideARequestPosition struct {
	URL            string
	MatchesByStart bool
	ShownAs        string
}

var URLsTheBrowserNeverLoads = []URLOutsideARequestPosition{
	{URL: "http://www.w3.org/2000/svg", ShownAs: "XML namespace name"},
	{URL: "http://www.w3.org/1999/xlink", ShownAs: "XML namespace name"},
	{URL: "http://www.w3.org/XML/1998/namespace", ShownAs: "XML namespace name"},
	{URL: "http://www.w3.org/1998/Math/MathML", ShownAs: "XML namespace name"},
	{URL: "http://", ShownAs: "scheme put in front of an address typed in Markdown, which becomes a link"},
	{URL: "https://", ShownAs: "scheme put in front of an address typed in the Config Dir editor, which becomes a link"},
	{URL: "https://github.com/sspross/customcode-go/releases", ShownAs: "link on the version, in the shortcuts overlay"},
	{URL: "https://github.com/sspross/customcode-go/blob/main/docs/network.md", ShownAs: "link to the network docs page, in the enroll dialog when the server's URL is localhost"},
	{URL: "https://github.com/sspross/customcode-go/blob/main/docs/harnesses.md", ShownAs: "link to the per-Harness table, on a Machine with no Harness CLI"},
	{URL: "https://github.com/sspross/customcode-go/blob/main/docs/what-leaves-your-machines.md", ShownAs: "link to the list of outbound connections, beside the enable control of the Editor Tunnel"},
	{URL: "https://github.com/${", MatchesByStart: true, ShownAs: "link to a repository, its pull requests and issues, and to a skill source"},
	{URL: "https://cli.github.com", ShownAs: "link to the install page of gh, in the repo status of a Machine without gh"},
	{URL: "https://claude.ai/install.sh", ShownAs: "text of a copyable install command"},
	{URL: "https://pi.dev/install.sh", ShownAs: "text of a copyable install command"},
	{URL: "https://opencode.ai/install", ShownAs: "text of a copyable install command"},
	{URL: "https://chatgpt.com/codex/install.sh", ShownAs: "text of a copyable install command"},
	{URL: "https://antigravity.google/cli/install.sh", ShownAs: "text of a copyable install command"},
	{URL: "https://react.dev/errors/", ShownAs: "text of a React error message"},
	{URL: "https://github.com/syntax-tree/hast-util-to-jsx-runtime", MatchesByStart: true, ShownAs: "text of a Markdown renderer error message"},
}

const (
	stylesheetReason      = "a stylesheet holds no links, the browser loads every URL in it"
	imageReason           = "an image holds no links the page shows, the browser loads every URL in it"
	dataFileReason        = "a manifest names only files of this server"
	pageReason            = "a page may name another host only in the href of an anchor"
	requestPositionReason = "a script hands this URL to a loader, so the browser requests it whatever the host"
	unknownURLReason      = "a script holds this URL and it is not listed in URLsTheBrowserNeverLoads; list it there only when the user clicks or copies it and the page never loads it"
	unknownFileReason     = "this check does not know the file type, so it cannot say what the browser loads from it"
	contextBytes          = 80
)

var (
	absoluteURL         = regexp.MustCompile("(?i)\\b(?:https?|wss?)://[^\\s\"'`<>\\\\)]*")
	protocolRelativeURL = regexp.MustCompile("[\"'`(=]\\s*(//[A-Za-z0-9-]+(?:\\.[A-Za-z0-9-]+)+[^\\s\"'`<>\\\\)]*)")
	stylesheetComment   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	inlineDataURL       = regexp.MustCompile("url\\(\\s*(?:\"data:[^\"]*\"|'data:[^']*'|data:[^)]*)\\s*\\)")
	anchorDestination   = regexp.MustCompile(`(?is)(<a\s[^>]*?href=)(?:"[^"]*"|'[^']*')`)
	namespaceAttribute  = regexp.MustCompile(`\bxmlns(?::[A-Za-z]+)?=(?:"[^"]*"|'[^']*')`)
	scriptLoader        = regexp.MustCompile("(?:\\b(?:fetch|import|importScripts|sendBeacon|WebSocket|EventSource|Worker|SharedWorker|Request)\\(\\s*|\\.open\\(\\s*[\"'`][A-Za-z]+[\"'`]\\s*,\\s*|\\bsrc(?:set)?\\s*[:=]\\s*|\\burl\\(\\s*|@import\\s*)[\"'`]?$")
	filesWithoutURLs    = map[string]bool{
		".png": true, ".ico": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true,
		".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".wasm": true,
	}
)

type locatedURL struct {
	url    string
	before string
}

func ThirdPartyRequestFindings(bundle fs.FS) ([]string, error) {
	var findings []string
	err := fs.WalkDir(bundle, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		extension := strings.ToLower(path.Ext(file))
		if filesWithoutURLs[extension] {
			return nil
		}
		content, err := fs.ReadFile(bundle, file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		for _, finding := range findingsInFile(extension, string(content)) {
			findings = append(findings, file+": "+finding)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(findings)
	return slices.Compact(findings), nil
}

func findingsInFile(extension, content string) []string {
	switch extension {
	case ".css":
		content = stylesheetComment.ReplaceAllString(content, "")
		content = inlineDataURL.ReplaceAllString(content, "url()")
		return everyURLIsAFinding(content, stylesheetReason)
	case ".svg":
		return everyURLIsAFinding(namespaceAttribute.ReplaceAllString(content, ""), imageReason)
	case ".json", ".webmanifest":
		return everyURLIsAFinding(content, dataFileReason)
	case ".html":
		content = anchorDestination.ReplaceAllString(content, "$1")
		return everyURLIsAFinding(namespaceAttribute.ReplaceAllString(content, ""), pageReason)
	case ".js", ".mjs":
		return findingsInScript(content)
	default:
		return []string{unknownFileReason}
	}
}

func everyURLIsAFinding(content, reason string) []string {
	var findings []string
	for _, located := range urlsIn(content) {
		findings = append(findings, located.url+": "+reason)
	}
	return findings
}

func findingsInScript(content string) []string {
	var findings []string
	for _, located := range urlsIn(content) {
		switch {
		case scriptLoader.MatchString(located.before):
			findings = append(findings, located.url+": "+requestPositionReason)
		case !isNeverLoaded(located.url):
			findings = append(findings, located.url+": "+unknownURLReason)
		}
	}
	return findings
}

func isNeverLoaded(url string) bool {
	for _, known := range URLsTheBrowserNeverLoads {
		if url == known.URL || known.MatchesByStart && strings.HasPrefix(url, known.URL) {
			return true
		}
	}
	return false
}

func urlsIn(content string) []locatedURL {
	var located []locatedURL
	for _, span := range absoluteURL.FindAllStringIndex(content, -1) {
		located = append(located, locatedURL{url: content[span[0]:span[1]], before: content[max(0, span[0]-contextBytes):span[0]]})
	}
	for _, span := range protocolRelativeURL.FindAllStringSubmatchIndex(content, -1) {
		located = append(located, locatedURL{url: content[span[2]:span[3]], before: content[max(0, span[2]-contextBytes):span[2]]})
	}
	return located
}
