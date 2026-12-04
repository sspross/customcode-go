package repostatus_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/repostatus"
	"github.com/sspross/customcode-go/internal/wire"
)

const quickTimeoutMilliseconds = 200

var programsTheStubsNeed = []string{"git", "cat", "sleep"}

type machine struct {
	t      *testing.T
	home   string
	tools  string
	system string
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	machine := &machine{t: t, home: t.TempDir(), tools: t.TempDir(), system: t.TempDir()}
	for _, program := range programsTheStubsNeed {
		installed, err := exec.LookPath(program)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(installed, filepath.Join(machine.system, program)); err != nil {
			t.Fatal(err)
		}
	}
	return machine
}

func (machine *machine) environment() []string {
	return []string{
		"HOME=" + machine.home,
		"PATH=" + machine.tools + ":" + machine.system,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=Dev", "GIT_AUTHOR_EMAIL=dev@customcode.example.com",
		"GIT_COMMITTER_NAME=Dev", "GIT_COMMITTER_EMAIL=dev@customcode.example.com",
	}
}

func (machine *machine) collector() *repostatus.Collector {
	return repostatus.New(repostatus.Options{HomeDirectory: machine.home, Environ: machine.environment})
}

func (machine *machine) status(directory string, includeGitHub bool) wire.RepoStatusResult {
	machine.t.Helper()
	result := machine.collector().Answer(context.Background(), wire.RepoStatus{RequestID: "request-1", Dir: directory, IncludeGitHub: includeGitHub})
	if !result.OK || result.Git == nil {
		machine.t.Fatalf("result = %+v; want a collected status", result)
	}
	return result
}

func (machine *machine) git(directory string, arguments ...string) string {
	machine.t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = machine.environment()
	printed, err := command.CombinedOutput()
	if err != nil {
		machine.t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, printed)
	}
	return strings.TrimSpace(string(printed))
}

func (machine *machine) write(path, content string) {
	machine.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		machine.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		machine.t.Fatal(err)
	}
}

func (machine *machine) commit(directory, file, content, subject string) {
	machine.t.Helper()
	machine.write(filepath.Join(directory, file), content)
	machine.git(directory, "add", file)
	machine.git(directory, "commit", "-q", "-m", subject)
}

func (machine *machine) repositoryWithoutOrigin() string {
	machine.t.Helper()
	directory := filepath.Join(machine.home, "projects", "solo")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		machine.t.Fatal(err)
	}
	machine.git(directory, "init", "-q", "-b", "main")
	machine.commit(directory, "README.md", "one\n", "Start")
	return directory
}

func (machine *machine) clone() string {
	machine.t.Helper()
	upstream := machine.repositoryWithoutOrigin()
	directory := filepath.Join(machine.home, "projects", "demo")
	machine.git(machine.home, "clone", "-q", upstream, directory)
	return directory
}

func (machine *machine) cloneOfGitHub() string {
	machine.t.Helper()
	directory := machine.clone()
	machine.git(directory, "remote", "set-url", "origin", "https://github.com/example/demo.git")
	return directory
}

func (machine *machine) tool(name, script string) {
	machine.t.Helper()
	path := filepath.Join(machine.tools, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		machine.t.Fatal(err)
	}
}

func (machine *machine) gh(script string) string {
	machine.t.Helper()
	calls := filepath.Join(machine.t.TempDir(), "gh-calls")
	machine.tool("gh", `printf '%s\n' "$*" >> `+calls+"\n"+script)
	return calls
}

func value(text *string) string {
	if text == nil {
		return "<null>"
	}
	return *text
}

func count(number *int) int {
	if number == nil {
		return -1
	}
	return *number
}

func (machine *machine) quickCollector() *repostatus.Collector {
	return repostatus.New(repostatus.Options{
		HomeDirectory: machine.home,
		Environ:       machine.environment,
		GitTimeout:    quickTimeoutMilliseconds * time.Millisecond,
		GitHubTimeout: quickTimeoutMilliseconds * time.Millisecond,
	})
}

type options = repostatus.Options

func (machine *machine) collectorWith(change func(*options)) *repostatus.Collector {
	configured := repostatus.Options{HomeDirectory: machine.home, Environ: machine.environment}
	change(&configured)
	return repostatus.New(configured)
}

func (machine *machine) quickGitHubCollector() *repostatus.Collector {
	return machine.collectorWith(func(options *options) { options.GitHubTimeout = quickTimeoutMilliseconds * time.Millisecond })
}
