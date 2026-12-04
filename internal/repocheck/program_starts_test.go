package repocheck_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/repocheck"
	"github.com/sspross/customcode-go/internal/startedprograms"
)

func ownPackageDirectoriesOf(t *testing.T, packagePattern string) []string {
	t.Helper()
	var directories []string
	for _, dependency := range dependenciesOf(t, packagePattern) {
		if directory, own := strings.CutPrefix(dependency, modulePath+"/"); own {
			directories = append(directories, directory)
		}
	}
	if len(directories) == 0 {
		t.Fatalf("%s depends on no package of this module", packagePattern)
	}
	return directories
}

func filesThatStartAProgram(t *testing.T, root string, packageDirectories []string) []string {
	t.Helper()
	files, err := repocheck.FilesThatStartAProgram(root, packageDirectories)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEveryFileOfTheOutpostThatStartsAProgramIsNamedByARowOfThePage(t *testing.T) {
	starting := filesThatStartAProgram(t, repositoryRoot(t), ownPackageDirectoriesOf(t, "./cmd/outpost"))
	named := startedprograms.OutpostCallSites()
	for _, file := range starting {
		if !slices.Contains(named, file) {
			t.Errorf("%s starts a program that no row of startedprograms.ByTheOutpost names; add the program to a row, name the file in its CallSites and run `make docs`", file)
		}
	}
	for _, file := range named {
		if !slices.Contains(starting, file) {
			t.Errorf("startedprograms.ByTheOutpost names %s, which starts no program in the Outpost any more; drop it and run `make docs`", file)
		}
	}
}

func TestTheServerStartsAProgramOnlyWhereThePageSaysSo(t *testing.T) {
	serverOnly := ownPackageDirectoriesOf(t, "./cmd/customcode")
	shared := ownPackageDirectoriesOf(t, "./cmd/outpost")
	serverOnly = slices.DeleteFunc(serverOnly, func(directory string) bool { return slices.Contains(shared, directory) })
	starting := filesThatStartAProgram(t, repositoryRoot(t), serverOnly)
	if !slices.Equal(starting, startedprograms.ServerCallSites) {
		t.Fatalf("the server starts a program in %q, the page accounts for %q; correct startedprograms.ServerCallSites and the sentence on the server in docs/what-leaves-your-machines.md", starting, startedprograms.ServerCallSites)
	}
}

func TestEveryWayToStartAProgramIsFound(t *testing.T) {
	root := t.TempDir()
	sources := map[string]string{
		"internal/a/command.go":  "package a\n\nimport \"os/exec\"\n\nvar _ = exec.Command(\"curl\")\n",
		"internal/a/context.go":  "package a\n\nimport run \"os/exec\"\n\nvar _ = run.CommandContext\n",
		"internal/a/literal.go":  "package a\n\nimport \"os/exec\"\n\nvar _ = &exec.Cmd{Path: \"/usr/bin/curl\"}\n",
		"internal/a/process.go":  "package a\n\nimport \"os\"\n\nvar _ = os.StartProcess\n",
		"internal/a/replace.go":  "package a\n\nimport \"syscall\"\n\nvar _ = syscall.Exec\n",
		"internal/a/fork.go":     "package a\n\nimport \"syscall\"\n\nvar _ = syscall.ForkExec\n",
		"internal/a/dot.go":      "package a\n\nimport . \"os/exec\"\n\nvar _ = Command(\"curl\")\n",
		"internal/a/quiet.go":    "package a\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n)\n\nvar _ = exec.LookPath\nvar _ = os.Getenv\nvar _ *exec.ExitError\n",
		"internal/a/run_test.go": "package a\n\nimport \"os/exec\"\n\nvar _ = exec.Command(\"curl\")\n",
		"internal/b/command.go":  "package b\n\nimport \"os/exec\"\n\nvar _ = exec.Command(\"curl\")\n",
	}
	for relativePath, source := range sources {
		plantGoFile(t, root, relativePath, source)
	}

	got := filesThatStartAProgram(t, root, []string{"internal/a"})
	want := []string{
		"internal/a/command.go", "internal/a/context.go", "internal/a/dot.go", "internal/a/fork.go",
		"internal/a/literal.go", "internal/a/process.go", "internal/a/replace.go",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEveryNamedCallSiteIsATrackedFile(t *testing.T) {
	root := repositoryRoot(t)
	for _, file := range append(startedprograms.OutpostCallSites(), startedprograms.ServerCallSites...) {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}
