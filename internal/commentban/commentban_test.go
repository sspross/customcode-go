package commentban_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/commentban"
)

func findingsIn(t *testing.T, source string) []commentban.Finding {
	t.Helper()
	findings, err := commentban.Check("planted.go", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func TestALineCommentIsAFinding(t *testing.T) {
	got := findingsIn(t, "package planted\n\n// explains nothing\nfunc Run() {}\n")

	want := []commentban.Finding{{File: "planted.go", Line: 3, Text: "// explains nothing"}}
	if !slices.Equal(got, want) {
		t.Errorf("findings %v, want %v", got, want)
	}
}

func TestABlockCommentIsAFindingNamedByItsFirstLine(t *testing.T) {
	got := findingsIn(t, "package planted\n\nfunc Run() {\n\t/* first\n\tsecond */\n}\n")

	want := []commentban.Finding{{File: "planted.go", Line: 4, Text: "/* first"}}
	if !slices.Equal(got, want) {
		t.Errorf("findings %v, want %v", got, want)
	}
}

func TestEveryCommentOfAGroupIsItsOwnFinding(t *testing.T) {
	got := findingsIn(t, "// one\n// two\npackage planted\n")

	want := []commentban.Finding{
		{File: "planted.go", Line: 1, Text: "// one"},
		{File: "planted.go", Line: 2, Text: "// two"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings %v, want %v", got, want)
	}
}

func TestAllowedCommentsAreNoFinding(t *testing.T) {
	allowed := map[string]string{
		"build constraint":            "//go:build linux\n\npackage planted\n",
		"embed directive":             "package planted\n\nimport _ \"embed\"\n\n//go:embed planted.go\nvar source string\n",
		"generate directive":          "package planted\n\n//go:generate go version\n",
		"noinline directive":          "package planted\n\n//go:noinline\nfunc Run() {}\n",
		"nolint with a reason":        "package planted\n\nfunc Run() {} //nolint:unused // called through reflection\n",
		"nolint naming two linters":   "package planted\n\nfunc Run() {} //nolint:unused,gosec // called through reflection\n",
		"comment markers in a string": "package planted\n\nconst text = \"// not a comment /* either */\"\n",
	}
	for name, source := range allowed {
		t.Run(name, func(t *testing.T) {
			if got := findingsIn(t, source); len(got) != 0 {
				t.Errorf("findings %v, want none", got)
			}
		})
	}
}

func TestLookalikesOfAllowedCommentsAreFindings(t *testing.T) {
	refused := map[string]string{
		"directive with a space":       "package planted\n\n// go:generate go version\n",
		"directive of another tool":    "package planted\n\n//export Run\nfunc Run() {}\n",
		"go prefix without a name":     "package planted\n\n//go: generate\n",
		"nolint without a linter":      "package planted\n\nfunc Run() {} //nolint\n",
		"nolint without a reason":      "package planted\n\nfunc Run() {} //nolint:unused\n",
		"nolint with a space":          "package planted\n\nfunc Run() {} // nolint:unused // reason\n",
		"nolint in a block comment":    "package planted\n\nfunc Run() {} /*nolint:unused // reason*/\n",
		"directive in a block comment": "package planted\n\n/*go:generate go version*/\n",
	}
	for name, source := range refused {
		t.Run(name, func(t *testing.T) {
			if got := findingsIn(t, source); len(got) != 1 {
				t.Errorf("findings %v, want exactly one", got)
			}
		})
	}
}

func TestSourceThatDoesNotParseIsAnError(t *testing.T) {
	_, err := commentban.Check("planted.go", []byte("package\n"))

	if err == nil {
		t.Error("no error for source without a package name")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckTreeFindsCommentsInEveryGoFileBelowTheRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cmd", "tool", "main.go"), "package main\n\n// entry\nfunc main() {}\n")
	writeFile(t, filepath.Join(root, "internal", "clean", "clean.go"), "package clean\n")
	writeFile(t, filepath.Join(root, "internal", "clean", "clean_test.go"), "package clean_test\n\n/* fixture */\n")
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "// not Go\n")

	got, err := commentban.CheckTree(root)
	if err != nil {
		t.Fatal(err)
	}

	want := []commentban.Finding{
		{File: "cmd/tool/main.go", Line: 3, Text: "// entry"},
		{File: "internal/clean/clean_test.go", Line: 3, Text: "/* fixture */"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings %v, want %v", got, want)
	}
}

func TestCheckTreeLeavesOutDirectoriesThatHoldNoSourceOfTheRepository(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{".git", "node_modules", "bin", "dist"} {
		writeFile(t, filepath.Join(root, directory, "foreign.go"), "package foreign\n\n// foreign\n")
	}
	writeFile(t, filepath.Join(root, "web", "node_modules", "dependency", "main.go"), "package main\n\n// foreign\n")

	got, err := commentban.CheckTree(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 0 {
		t.Errorf("findings %v, want none", got)
	}
}

func TestFindingReadsAsFileLineAndComment(t *testing.T) {
	got := commentban.Finding{File: "cmd/tool/main.go", Line: 3, Text: "// entry"}.String()

	want := "cmd/tool/main.go:3: comment \"// entry\""
	if got != want {
		t.Errorf("finding reads %q, want %q", got, want)
	}
}
