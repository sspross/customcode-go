package repocheck_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var directoriesLeftOutOfARepositoryCopy = map[string]bool{
	".git":         true,
	"bin":          true,
	"dist":         true,
	"node_modules": true,
}

func repositoryCopy(t *testing.T) string {
	t.Helper()
	root := repositoryRoot(t)
	destination := t.TempDir()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if directoriesLeftOutOfARepositoryCopy[entry.Name()] {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return destination
}

func plant(t *testing.T, directory, file, content string) {
	t.Helper()
	path := filepath.Join(directory, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeTarget(t *testing.T, directory string, arguments ...string) (string, error) {
	t.Helper()
	command := exec.Command("make", append([]string{"--no-print-directory", "-C", directory}, arguments...)...)
	command.Env = environmentWithoutMakeVariables()
	output, err := command.CombinedOutput()
	return string(output), err
}

func skipWhenShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs the linters over a copy of the repository")
	}
}

func TestLintFailsOnAPlantedUncheckedError(t *testing.T) {
	skipWhenShort(t)
	directory := repositoryCopy(t)
	plant(t, directory, "internal/planted/planted.go", "package planted\n\nimport \"os\"\n\nfunc Remove() {\n\tos.Remove(\"planted\")\n}\n")

	output, err := makeTarget(t, directory, "lint.golangci")

	if err == nil {
		t.Fatalf("make lint.golangci passed over an unchecked error\n%s", output)
	}
	if !strings.Contains(output, "internal/planted/planted.go:6:11: Error return value of `os.Remove` is not checked (errcheck)") {
		t.Errorf("output does not name the unchecked error\n%s", output)
	}
}

func TestLintFailsOnAPlantedUnformattedFile(t *testing.T) {
	skipWhenShort(t)
	directory := repositoryCopy(t)
	plant(t, directory, "internal/planted/planted.go", "package planted\n\nfunc Run() {\n    return\n}\n")

	output, err := makeTarget(t, directory, "lint.golangci")

	if err == nil {
		t.Fatalf("make lint.golangci passed over an unformatted file\n%s", output)
	}
	if !strings.Contains(output, "internal/planted/planted.go:4:1: File is not properly formatted (gofmt)") {
		t.Errorf("output does not name the unformatted file\n%s", output)
	}
}

func TestLintFailsOnAPlantedComment(t *testing.T) {
	directory := repositoryCopy(t)
	plant(t, directory, "internal/planted/planted.go", "package planted\n\n// Run does nothing.\nfunc Run() {}\n")

	output, err := makeTarget(t, directory, "lint.comments")

	if err == nil {
		t.Fatalf("make lint.comments passed over a comment\n%s", output)
	}
	if !strings.Contains(output, "internal/planted/planted.go:3: comment \"// Run does nothing.\"\n") {
		t.Errorf("output does not name the comment\n%s", output)
	}
}

func TestLintRunsEveryLintStep(t *testing.T) {
	output, err := makeTarget(t, repositoryRoot(t), "--dry-run", "--assume-old=web/node_modules", "lint", "GOLANGCI_LINT=golangci-lint", "GOVULNCHECK=govulncheck", "AST_GREP=ast-grep")
	if err != nil {
		t.Fatalf("make --dry-run lint: %v\n%s", err, output)
	}

	want := "golangci-lint run\ngo run ./internal/tools/commentban .\ngo mod tidy -diff\ngovulncheck ./...\n" +
		"ast-grep test --skip-snapshot-tests\nast-grep scan\nbash scripts/check_no_ast_grep_ignore.sh\n" +
		"cd web && npm run lint\ncd web && npm run lint:canaries\ncd web && npm run typecheck\ncd web && npm run --silent contrast\n" +
		"sh scripts/shellcheck.sh internal/outpostdist/install.sh scripts/*.sh scripts/install-test/*.sh scripts/rehearsal/*.sh\n" +
		"sh scripts/zizmor.sh .\n" +
		"sh scripts/check-schema-fresh.sh internal/api/types.gen.go web/src/spa/api/schema.d.ts\n"
	if !strings.HasSuffix(output, want) {
		t.Errorf("make lint would run %q, want it to end with %q", output, want)
	}
}
