package repocheck_test

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/repocheck"
)

var pythonSuffixes = []string{".py", ".pyc", ".pyi"}

var pythonToolingFiles = []string{
	"pyproject.toml",
	"uv.lock",
	"requirements.txt",
	".python-version",
	".pre-commit-config.yaml",
}

var pathsNotCarriedOver = []string{
	"web.sh",
	".template.json",
	"deploy/",
	"scripts/deploy.sh",
	"scripts/dev.sh",
	"docs/deploying.md",
	"docs/how-it-works.md",
	"docs/research/",
	"docs/design/prototype/",
	"docs/design/screenshots/",
}

var carriedTrees = []string{"web/", "ast-grep/", "internal/web/", "sgconfig.yml", "scripts/check_no_ast_grep_ignore.sh"}

func containerProductName() string {
	return strings.Join([]string{"orb", "stack"}, "")
}

func isPython(file string) bool {
	return slices.Contains(pythonSuffixes, path.Ext(file)) || slices.Contains(pythonToolingFiles, path.Base(file))
}

func isNotCarriedOver(file string) bool {
	if slices.Contains(strings.Split(file, "/"), "node_modules") {
		return true
	}
	return slices.ContainsFunc(pathsNotCarriedOver, func(excluded string) bool {
		if strings.HasSuffix(excluded, "/") {
			return strings.HasPrefix(file, excluded)
		}
		return file == excluded
	})
}

func isCarried(file string) bool {
	return slices.ContainsFunc(carriedTrees, func(tree string) bool {
		return strings.HasPrefix(file, tree)
	})
}

func filter(paths []string, keep func(string) bool) []string {
	var kept []string
	for _, file := range paths {
		if keep(file) {
			kept = append(kept, file)
		}
	}
	return kept
}

func trackedFiles(t *testing.T) []string {
	t.Helper()
	paths, err := repocheck.TrackedFiles(t.Context(), repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestTheSPAIsTracked(t *testing.T) {
	paths := trackedFiles(t)
	for _, file := range []string{
		"web/package.json",
		"web/package-lock.json",
		"web/src/main.tsx",
		"web/public/manifest.webmanifest",
		"web/public/icons/favicon.svg",
		"ast-grep/rules/no-comments.yml",
		"ast-grep/rules/no-effects-outside-hooks.yml",
		"sgconfig.yml",
		"internal/web/base.html",
	} {
		if !slices.Contains(paths, file) {
			t.Errorf("%s is not tracked", file)
		}
	}
}

func TestNoPythonIsTracked(t *testing.T) {
	if found := filter(trackedFiles(t), isPython); len(found) > 0 {
		t.Errorf("Python files are tracked: %q", found)
	}
}

func TestPythonIsRecognised(t *testing.T) {
	paths := []string{"web/scripts/render_icons.py", "uv.lock", "web/pyproject.toml", "web/src/spa/python.ts", "web/package.json"}
	want := []string{"web/scripts/render_icons.py", "uv.lock", "web/pyproject.toml"}
	if got := filter(paths, isPython); !slices.Equal(got, want) {
		t.Errorf("recognised %q, want %q", got, want)
	}
}

func TestNoFileLeftBehindByTheSpecIsTracked(t *testing.T) {
	if found := filter(trackedFiles(t), isNotCarriedOver); len(found) > 0 {
		t.Errorf("files the spec leaves behind are tracked: %q", found)
	}
}

func TestFilesLeftBehindAreRecognised(t *testing.T) {
	paths := []string{
		"node_modules/.vite/vitest/results.json",
		"web/node_modules/react/index.js",
		"docs/design/screenshots/sidebar.png",
		"docs/design/design-notes.md",
		"deploy/customcode.service",
		"scripts/deploy.sh",
		"scripts/licenses.sh",
		"web.sh",
		"web/package.json",
	}
	want := []string{
		"node_modules/.vite/vitest/results.json",
		"web/node_modules/react/index.js",
		"docs/design/screenshots/sidebar.png",
		"deploy/customcode.service",
		"scripts/deploy.sh",
		"web.sh",
	}
	if got := filter(paths, isNotCarriedOver); !slices.Equal(got, want) {
		t.Errorf("recognised %q, want %q", got, want)
	}
}

func TestNoCarriedFileNamesTheContainerProduct(t *testing.T) {
	root := repositoryRoot(t)
	carried := filter(trackedFiles(t), isCarried)
	if len(carried) < 200 {
		t.Fatalf("only %d carried files are tracked", len(carried))
	}
	for _, file := range carried {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(content)), containerProductName()) {
			t.Errorf("%s names the container product", file)
		}
	}
}
