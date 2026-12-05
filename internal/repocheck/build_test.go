package repocheck_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repositoryRoot(t *testing.T) string {
	t.Helper()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(workingDirectory, "..", "..")
}

func makeBuild(t *testing.T, variables ...string) string {
	t.Helper()
	binDirectory := t.TempDir()
	arguments := append([]string{"-C", repositoryRoot(t), "build", "BIN_DIR=" + binDirectory}, variables...)
	command := exec.Command("make", arguments...)
	command.Env = environmentWithoutMakeVariables()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("make build: %v\n%s", err, output)
	}
	return binDirectory
}

func environmentWithoutMakeVariables() []string {
	var environment []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "MAKEFLAGS=") || strings.HasPrefix(entry, "MAKEOVERRIDES=") || strings.HasPrefix(entry, "MFLAGS=") {
			continue
		}
		environment = append(environment, entry)
	}
	return environment
}

type invocation struct {
	stdout   string
	stderr   string
	exitCode int
}

func invoke(t *testing.T, binary string, arguments ...string) invocation {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command(binary, arguments...)
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		t.Fatalf("run %s: %v", binary, err)
	}
	return invocation{stdout: stdout.String(), stderr: stderr.String(), exitCode: command.ProcessState.ExitCode()}
}

func TestMakeBuildWritesBothBinariesThatPrintTheDefaultVersion(t *testing.T) {
	binDirectory := makeBuild(t)

	for _, name := range []string{"customcode", "outpost"} {
		result := invoke(t, filepath.Join(binDirectory, name), "version")
		if result.exitCode != 0 || result.stdout != "dev\n" {
			t.Errorf("%s version: exit code %d, stdout %q, want 0 and %q", name, result.exitCode, result.stdout, "dev\n")
		}
	}
}

func TestMakeBuildStampsTheGivenVersionIntoBothBinaries(t *testing.T) {
	binDirectory := makeBuild(t, "VERSION=1.2.3-rc.1")

	for _, name := range []string{"customcode", "outpost"} {
		result := invoke(t, filepath.Join(binDirectory, name), "version")
		if result.exitCode != 0 || result.stdout != "1.2.3-rc.1\n" {
			t.Errorf("%s version: exit code %d, stdout %q, want 0 and %q", name, result.exitCode, result.stdout, "1.2.3-rc.1\n")
		}
	}
}

var versionCommandLine = regexp.MustCompile(`\nCommands:\n(  .*\n)*  version +print the version of this build\n`)

func TestBothBinariesRefuseAnUnknownCommandAndListTheirCommands(t *testing.T) {
	binDirectory := makeBuild(t)

	for _, name := range []string{"customcode", "outpost"} {
		result := invoke(t, filepath.Join(binDirectory, name), "no-such-command")
		if result.exitCode != 2 {
			t.Errorf("%s: exit code %d, want 2", name, result.exitCode)
		}
		wantStart := name + ": unknown command \"no-such-command\"\n"
		if !strings.HasPrefix(result.stderr, wantStart) {
			t.Errorf("%s: stderr %q does not start with %q", name, result.stderr, wantStart)
		}
		if !versionCommandLine.MatchString(result.stderr) {
			t.Errorf("%s: stderr %q does not list the version command", name, result.stderr)
		}
	}
}
