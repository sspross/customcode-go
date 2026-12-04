package repocheck_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const seededStatuslineDeadlineSeconds = 5

func seededStatusLineCommand(t *testing.T, harnessKey string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "internal", "agentconfig", "tree", harnessKey, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.StatusLine.Command == "" {
		t.Fatalf("the seeded %s settings name no statusLine.command", harnessKey)
	}
	return settings.StatusLine.Command
}

func homeWithInstalledOutpost(t *testing.T) string {
	t.Helper()
	binary, err := os.ReadFile(filepath.Join(makeBuild(t), "outpost"))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	directory := filepath.Join(home, ".customcode", "outpost")
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "outpost"), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

func runThroughShell(t *testing.T, home, commandLine, stdin string) invocation {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command("sh", "-c", commandLine)
	command.Dir = home
	command.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	command.Stdin = strings.NewReader(stdin)
	command.Stdout = &stdout
	command.Stderr = &stderr
	command.WaitDelay = time.Second
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.AfterFunc(seededStatuslineDeadlineSeconds*time.Second, func() { _ = command.Process.Kill() })
	defer deadline.Stop()
	_ = command.Wait()
	return invocation{stdout: stdout.String(), stderr: stderr.String(), exitCode: command.ProcessState.ExitCode()}
}

func TestTheSeededStatusLineCommandsPrintOneLineOnAMachine(t *testing.T) {
	home := homeWithInstalledOutpost(t)
	project := filepath.Join(home, "projects", "app")

	cases := []struct {
		harnessKey string
		stdin      string
		want       string
	}{
		{"claude", `{"model": {"id": "claude-opus-4-7"}, "workspace": {"current_dir": "` + project + `"}, "context_window": {"used_percentage": 42.9}}`, "claude-opus-4-7 · 42% · app\n"},
		{"claude", `{"model": {"id": "claude-opus-4-7"}, "workspace": {"current_dir": "` + home + `"}}`, "claude-opus-4-7 · 0% · ~\n"},
		{"claude", "\x00\xff not a payload {{{", "0% · .\n"},
		{"claude", "", "0% · .\n"},
		{"antigravity", `{"cwd": "` + project + `", "model": {"display_name": "Gemini 3 Pro"}, "context_window": {"used_percentage": 7}}`, "Gemini 3 Pro · 7% · app\n"},
		{"antigravity", "\x00\xff not a payload {{{", "0% · .\n"},
	}
	for _, testCase := range cases {
		result := runThroughShell(t, home, seededStatusLineCommand(t, testCase.harnessKey), testCase.stdin)
		if result.exitCode != 0 || result.stdout != testCase.want || result.stderr != "" {
			t.Errorf("%s, stdin %q: exit code %d, stdout %q, stderr %q; want 0, %q and no stderr",
				testCase.harnessKey, testCase.stdin, result.exitCode, result.stdout, result.stderr, testCase.want)
		}
	}
}
