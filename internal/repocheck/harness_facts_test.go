package repocheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
)

const harnessPackage = modulePath + "/internal/harness"

func TestBothBinariesCanImportTheHarnessFacts(t *testing.T) {
	for _, dependency := range dependenciesOf(t, "./internal/harness") {
		if strings.HasPrefix(dependency, modulePath) && dependency != harnessPackage {
			t.Errorf("internal/harness depends on %s; it must depend on the standard library only", dependency)
		}
	}
}

func identifyingHarnessFacts() []string {
	var facts []string
	for _, each := range harness.All() {
		for _, fact := range []string{
			each.SpawnEnvVar,
			each.ConfigDirTargetTilde,
			each.ConfigDirLinkTilde,
			each.SettingsMergeTargetTilde,
			each.LoginFilename,
		} {
			if fact != "" {
				facts = append(facts, fact)
			}
		}
	}
	return facts
}

func stringLiteralsOf(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var literals []string
	ast.Inspect(file, func(node ast.Node) bool {
		literal, isLiteral := node.(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatalf("unquote %s in %s: %v", literal.Value, path, err)
		}
		literals = append(literals, value)
		return true
	})
	return literals
}

func mirroredHarnessFacts(t *testing.T, root string) []string {
	t.Helper()
	facts := identifyingHarnessFacts()
	var mirrored []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if relative == filepath.Join("internal", "harness") || entry.Name() == "node_modules" ||
				(strings.HasPrefix(entry.Name(), ".") && relative != ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		for _, literal := range stringLiteralsOf(t, path) {
			for _, fact := range facts {
				if strings.Contains(literal, fact) {
					mirrored = append(mirrored, relative+": "+fact)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return mirrored
}

func TestNoGoFileOutsideTheHarnessPackageRetypesAHarnessFact(t *testing.T) {
	for _, mirror := range mirroredHarnessFacts(t, repositoryRoot(t)) {
		t.Errorf("%s is typed out again; read it from internal/harness", mirror)
	}
}

func TestARetypedHarnessFactIsFound(t *testing.T) {
	root := t.TempDir()
	writeGoSource(t, filepath.Join(root, "internal", "outpost", "apply.go"),
		"package outpost\n\nconst target = \"~/.customcode/claude/settings.json\"\n")
	writeGoSource(t, filepath.Join(root, "internal", "harness", "harness.go"),
		"package harness\n\nconst variable = \"CODEX_HOME\"\n")
	writeGoSource(t, filepath.Join(root, "internal", "outpost", "apply_test.go"),
		"package outpost\n\nconst variable = \"CODEX_HOME\"\n")
	got := mirroredHarnessFacts(t, root)
	want := filepath.Join("internal", "outpost", "apply.go") + ": ~/.customcode/claude"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("mirrored facts = %v, want [%s]", got, want)
	}
}

func writeGoSource(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}
