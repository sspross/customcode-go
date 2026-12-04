package repocheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const outboundPackageDirectory = "internal/outbound"

var forbiddenOutsideOutbound = map[string][]string{
	"net/http": {
		"Get", "Head", "Post", "PostForm",
		"DefaultClient", "DefaultTransport", "NewFileTransport", "NewFileTransportFS",
	},
	"net": {
		"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP",
	},
	"crypto/tls": {
		"Dial", "DialWithDialer", "Client",
	},
}

var forbiddenUnlessBehindAPointer = map[string][]string{
	"net/http":   {"Client", "Transport"},
	"net":        {"Dialer"},
	"crypto/tls": {"Dialer"},
}

func directClientUses(t *testing.T, root string) []string {
	t.Helper()
	var findings []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relativePath = filepath.ToSlash(relativePath)
		if entry.IsDir() {
			if relativePath == outboundPackageDirectory || entry.Name() == "node_modules" || entry.Name() == "testdata" || (strings.HasPrefix(entry.Name(), ".") && relativePath != ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(relativePath, ".go") || strings.HasSuffix(relativePath, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		findings = append(findings, directClientUsesInFile(t, relativePath, source)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func directClientUsesInFile(t *testing.T, relativePath string, source []byte) []string {
	t.Helper()
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, relativePath, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", relativePath, err)
	}
	var findings []string
	report := func(position token.Pos, what string) {
		findings = append(findings, relativePath+":"+strconv.Itoa(fileSet.Position(position).Line)+": "+what)
	}

	importPathOfName := map[string]string{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("%s: import path %s: %v", relativePath, spec.Path.Value, err)
		}
		if _, watched := forbiddenOutsideOutbound[importPath]; !watched {
			continue
		}
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." || name == "_" {
			report(spec.Pos(), "import of "+importPath+" as "+name+" hides its use from the outbound check")
			continue
		}
		importPathOfName[name] = importPath
	}

	var ancestors []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			ancestors = ancestors[:len(ancestors)-1]
			return true
		}
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector {
			if qualifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier {
				importPath := importPathOfName[qualifier.Name]
				_, behindAPointer := ancestors[len(ancestors)-1].(*ast.StarExpr)
				switch {
				case slices.Contains(forbiddenOutsideOutbound[importPath], selector.Sel.Name):
					report(selector.Pos(), importPath+"."+selector.Sel.Name+" outside "+outboundPackageDirectory)
				case slices.Contains(forbiddenUnlessBehindAPointer[importPath], selector.Sel.Name) && !behindAPointer:
					report(selector.Pos(), "a "+importPath+"."+selector.Sel.Name+" built outside "+outboundPackageDirectory)
				}
			}
		}
		ancestors = append(ancestors, node)
		return true
	})
	return findings
}

func TestNoDirectClientOrDialerOutsideTheOutboundPackage(t *testing.T) {
	for _, finding := range directClientUses(t, repositoryRoot(t)) {
		t.Errorf("%s; take the client or dialer from an outbound.Gate", finding)
	}
}

func plantGoFile(t *testing.T, root, relativePath, source string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relativePath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlantedHTTPGetOutsideTheOutboundPackageIsReported(t *testing.T) {
	root := t.TempDir()
	plantGoFile(t, root, "internal/skillimport/fetch.go", `package skillimport

import "net/http"

func fetch() {
	_, _ = http.Get("https://codeload.github.com/")
}
`)

	got := directClientUses(t, root)
	want := []string{"internal/skillimport/fetch.go:6: net/http.Get outside internal/outbound"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEveryDirectWayToAClientOrDialerIsReported(t *testing.T) {
	root := t.TempDir()
	plantGoFile(t, root, "cmd/outpost/dial.go", `package main

import (
	"crypto/tls"
	"net"
	web "net/http"
)

var zeroClient web.Client

func dial() {
	_ = web.DefaultClient
	_ = web.DefaultTransport
	_ = &web.Client{}
	_ = new(web.Transport)
	_, _ = web.Head("https://server.example/")
	_, _ = web.Post("https://server.example/", "text/plain", nil)
	_, _ = net.Dial("tcp", "server.example:443")
	_, _ = net.DialTimeout("tcp", "server.example:443", 0)
	_ = net.Dialer{}
	_, _ = tls.Dial("tcp", "server.example:443", nil)
	_ = tls.Dialer{}
}
`)

	got := directClientUses(t, root)
	want := []string{
		"cmd/outpost/dial.go:9: a net/http.Client built outside internal/outbound",
		"cmd/outpost/dial.go:12: net/http.DefaultClient outside internal/outbound",
		"cmd/outpost/dial.go:13: net/http.DefaultTransport outside internal/outbound",
		"cmd/outpost/dial.go:14: a net/http.Client built outside internal/outbound",
		"cmd/outpost/dial.go:15: a net/http.Transport built outside internal/outbound",
		"cmd/outpost/dial.go:16: net/http.Head outside internal/outbound",
		"cmd/outpost/dial.go:17: net/http.Post outside internal/outbound",
		"cmd/outpost/dial.go:18: net.Dial outside internal/outbound",
		"cmd/outpost/dial.go:19: net.DialTimeout outside internal/outbound",
		"cmd/outpost/dial.go:20: a net.Dialer built outside internal/outbound",
		"cmd/outpost/dial.go:21: crypto/tls.Dial outside internal/outbound",
		"cmd/outpost/dial.go:22: a crypto/tls.Dialer built outside internal/outbound",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDotImportOfAWatchedPackageIsReported(t *testing.T) {
	root := t.TempDir()
	plantGoFile(t, root, "internal/api/fetch.go", `package api

import . "net/http"

func fetch() {
	_, _ = Get("https://server.example/")
}
`)

	got := directClientUses(t, root)
	want := []string{"internal/api/fetch.go:3: import of net/http as . hides its use from the outbound check"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestClientsHandedOverAndServersAreNotReported(t *testing.T) {
	root := t.TempDir()
	plantGoFile(t, root, "internal/skillimport/fetch.go", `package skillimport

import (
	"net"
	"net/http"
)

type importer struct {
	client *http.Client
	dialer *net.Dialer
}

func serve(listener net.Listener, client *http.Client) error {
	request, err := http.NewRequest(http.MethodGet, "https://codeload.github.com/", nil)
	if err != nil {
		return err
	}
	if _, err := client.Do(request); err != nil {
		return err
	}
	return http.Serve(listener, http.NewServeMux())
}
`)
	plantGoFile(t, root, "internal/outbound/gate.go", `package outbound

import "net/http"

var client = &http.Client{}
`)
	plantGoFile(t, root, "internal/skillimport/fetch_test.go", `package skillimport

import "net/http"

var client = &http.Client{}
`)

	if got := directClientUses(t, root); len(got) != 0 {
		t.Fatalf("reported %q, want nothing", got)
	}
}
