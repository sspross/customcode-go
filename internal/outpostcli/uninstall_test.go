package outpostcli_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/outposttunnel"
	"github.com/sspross/customcode-go/internal/outposttunnel/codestub"
)

const (
	unitInHome        = ".config/systemd/user/customcode-outpost.service"
	plistInHome       = "Library/LaunchAgents/com.customcode.outpost.plist"
	carriedSettings   = "{\n  \"statusLine\": {\"command\": \"~/.customcode/outpost/outpost statusline --harness antigravity\"},\n  \"theme\": \"dark\"\n}\n"
	mergedSettings    = "{\n  \"statusLine\": {\"command\": \"~/.customcode/outpost/outpost statusline --harness antigravity\"},\n  \"theme\": \"dark\",\n  \"trustedWorkspaces\": [\"/srv/app\"]\n}\n"
	stopSystemdUnit   = "systemctl --user stop customcode-outpost.service"
	bootoutGUIAgent   = "launchctl bootout gui/501/com.customcode.outpost"
	projectFileInHome = "projects/app/main.go"
)

type uninstallFixture struct {
	home         string
	operatingOS  string
	failingCalls map[string]bool
	calls        []string
	onCall       func(call string)
	stdout       bytes.Buffer
	stderr       bytes.Buffer
}

func (fixture *uninstallFixture) path(inHome string) string {
	return filepath.Join(fixture.home, filepath.FromSlash(inHome))
}

func (fixture *uninstallFixture) plant(t *testing.T, inHome, content string) {
	t.Helper()
	path := fixture.path(inHome)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (fixture *uninstallFixture) link(t *testing.T, inHome, destination string) {
	t.Helper()
	path := fixture.path(inHome)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(destination, path); err != nil {
		t.Fatal(err)
	}
}

func newUninstallFixture(t *testing.T, operatingSystem string) *uninstallFixture {
	t.Helper()
	fixture := &uninstallFixture{home: t.TempDir(), operatingOS: operatingSystem, failingCalls: map[string]bool{}}
	serviceFile := unitInHome
	if operatingSystem == "darwin" {
		serviceFile = plistInHome
	}
	for inHome, content := range map[string]string{
		serviceFile:                            "planted service file\n",
		".customcode/outpost/outpost":          "#!/bin/sh\n",
		".customcode/outpost/config.json":      `{"endpoints":["https://customcode.example.com"],"credential":"secret"}`,
		".customcode/outpost/outpost.log":      "started\n",
		".customcode/outpost/outpost.previous": "#!/bin/sh\n",

		".customcode/claude/hash":                                "abc\n",
		".customcode/claude/CLAUDE.md":                           "@CUSTOMCODE.md\n",
		".customcode/claude/CUSTOMCODE.md":                       "words\n",
		".customcode/claude/settings.json":                       "{}\n",
		".customcode/claude/skills/customcode-notebook/SKILL.md": "skill\n",
		".customcode/claude/skills/tdd/scripts/run.sh":           "script\n",
		".customcode/claude/.credentials.json":                   "claude login\n",
		".customcode/claude/projects/-srv-app/a.jsonl":           "claude transcript\n",
		".customcode/claude/notes.txt":                           "my own notes\n",
		".customcode/claude/skills/mine/SKILL.md":                "a skill customcode never carried\n",
		".customcode/claude/.customcode-manifest.json":           `{"paths":["CLAUDE.md","CUSTOMCODE.md","settings.json","skills/customcode-notebook/SKILL.md","skills/tdd/scripts/run.sh"]}`,

		".customcode/pi/hash":                      "abc\n",
		".customcode/pi/AGENTS.md":                 "mine\n",
		".customcode/pi/APPEND_SYSTEM.md":          "words\n",
		".customcode/pi/auth.json":                 "pi login\n",
		".customcode/pi/trust.json":                "pi trust\n",
		".customcode/pi/sessions/a.jsonl":          "pi session\n",
		".customcode/pi/.customcode-manifest.json": `{"paths":["AGENTS.md","APPEND_SYSTEM.md"]}`,

		".customcode/opencode/hash":          "abc\n",
		".customcode/opencode/opencode.json": "{}\n",
		".customcode/opencode/CUSTOMCODE.md": "words\n",

		".customcode/codex/hash":                      "abc\n",
		".customcode/codex/config.toml":               "",
		".customcode/codex/skills/tdd/SKILL.md":       "skill\n",
		".customcode/codex/auth.json":                 "codex login\n",
		".customcode/codex/state_5.sqlite":            "codex state\n",
		".customcode/codex/sessions/2026/a":           "codex session\n",
		".customcode/codex/skills/.system/x/SKILL.md": "codex's own skill\n",
		".customcode/codex/.customcode-manifest.json": `{"paths":["config.toml","skills/tdd/SKILL.md"]}`,

		".customcode/antigravity/hash":                      "abc\n",
		".customcode/antigravity/settings.json":             carriedSettings,
		".customcode/antigravity/rules/customcode.md":       "words\n",
		".customcode/antigravity/config.json":               "agy state\n",
		".customcode/antigravity/projects/app/notes":        "agy project state\n",
		".customcode/antigravity/.customcode-manifest.json": `{"paths":["settings.json","rules/customcode.md"]}`,

		".gemini/config.pre-customcode/AGENTS.md": "from before customcode\n",
		".gemini/antigravity-cli/settings.json":   mergedSettings,
		projectFileInHome:                         "package main\n",
	} {
		fixture.plant(t, inHome, content)
	}
	fixture.link(t, ".gemini/config", fixture.path(".customcode/antigravity"))
	return fixture
}

func (fixture *uninstallFixture) thisMachine() (outpostservice.Host, error) {
	return outpostservice.Host{
		OS:            fixture.operatingOS,
		HomeDirectory: fixture.home,
		Username:      "dev",
		UID:           501,
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			call := strings.Join(append([]string{name}, args...), " ")
			fixture.calls = append(fixture.calls, call)
			if fixture.onCall != nil {
				fixture.onCall(call)
			}
			if fixture.failingCalls[call] {
				return "", errServiceCommandFailed
			}
			return "", nil
		},
		Sleep: func(time.Duration) {},
	}, nil
}

func (fixture *uninstallFixture) uninstall(args ...string) int {
	fixture.stdout.Reset()
	fixture.stderr.Reset()
	fixture.calls = nil
	commands := []cli.Command{outpostcli.UninstallCommand(fixture.thisMachine)}
	return cli.Run("outpost", commands, append([]string{"uninstall"}, args...), &fixture.stdout, &fixture.stderr)
}

func (fixture *uninstallFixture) assertGone(t *testing.T, inHomePaths ...string) {
	t.Helper()
	for _, inHome := range inHomePaths {
		if _, err := os.Lstat(fixture.path(inHome)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there (error %v)", inHome, err)
		}
	}
}

func (fixture *uninstallFixture) assertContent(t *testing.T, inHome, want string) {
	t.Helper()
	content, err := os.ReadFile(fixture.path(inHome))
	if err != nil {
		t.Errorf("%s: %v", inHome, err)
		return
	}
	if string(content) != want {
		t.Errorf("%s holds %q, want %q", inHome, content, want)
	}
}

func (fixture *uninstallFixture) remainingFiles(t *testing.T) []string {
	t.Helper()
	var remaining []string
	err := filepath.WalkDir(fixture.home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			relative, _ := filepath.Rel(fixture.home, path)
			remaining = append(remaining, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return remaining
}

func (fixture *uninstallFixture) assertOutputHas(t *testing.T, wantedLines ...string) {
	t.Helper()
	for _, line := range wantedLines {
		if !strings.Contains(fixture.stdout.String(), line+"\n") {
			t.Errorf("stdout has no line %q:\n%s", line, fixture.stdout.String())
		}
	}
}

var filesLeftAfterUninstall = []string{
	".customcode/antigravity/config.json",
	".customcode/antigravity/projects/app/notes",
	".customcode/claude/.credentials.json",
	".customcode/claude/notes.txt",
	".customcode/claude/projects/-srv-app/a.jsonl",
	".customcode/claude/skills/mine/SKILL.md",
	".customcode/codex/auth.json",
	".customcode/codex/sessions/2026/a",
	".customcode/codex/skills/.system/x/SKILL.md",
	".customcode/codex/state_5.sqlite",
	".customcode/opencode/CUSTOMCODE.md",
	".customcode/opencode/hash",
	".customcode/opencode/opencode.json",
	".customcode/pi/auth.json",
	".customcode/pi/sessions/a.jsonl",
	".customcode/pi/trust.json",
	".gemini/antigravity-cli/settings.json",
	".gemini/config/AGENTS.md",
	projectFileInHome,
}

func TestUninstallIsACommandOfTheOutpostWithASummary(t *testing.T) {
	for _, command := range outpostcli.Commands() {
		if command.Name == "uninstall" && command.Summary != "" {
			return
		}
	}
	t.Fatal("the Outpost has no uninstall command")
}

func TestUninstallTakesNoArguments(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")

	if exitCode := fixture.uninstall("--force"); exitCode != 2 || !strings.Contains(fixture.stderr.String(), "Usage: outpost uninstall") {
		t.Errorf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertContent(t, ".customcode/outpost/outpost", "#!/bin/sh\n")
	if len(fixture.calls) != 0 {
		t.Errorf("service commands ran: %v", fixture.calls)
	}
}

func TestUninstallOnLinuxDeletesOnlyThePathsOfEachManifestAndLeavesADirectoryWithoutOneUntouched(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, filesLeftAfterUninstall) {
		t.Errorf("files left:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(filesLeftAfterUninstall, "\n  "))
	}
	fixture.assertGone(t, unitInHome, ".customcode/outpost", ".customcode/claude/skills/tdd", ".customcode/claude/skills/customcode-notebook", ".customcode/codex/skills/tdd", ".customcode/antigravity/rules", ".gemini/config.pre-customcode")
	info, err := os.Lstat(fixture.path(".gemini/config"))
	if err != nil || !info.IsDir() {
		t.Errorf(".gemini/config is not the directory that was renamed aside: %v, %v", info, err)
	}
	fixture.assertContent(t, ".customcode/claude/.credentials.json", "claude login\n")
	fixture.assertContent(t, ".customcode/claude/projects/-srv-app/a.jsonl", "claude transcript\n")
	fixture.assertContent(t, ".customcode/claude/notes.txt", "my own notes\n")
	fixture.assertContent(t, ".customcode/opencode/hash", "abc\n")
	fixture.assertContent(t, ".gemini/antigravity-cli/settings.json", mergedSettings)
	if fixture.stderr.Len() != 0 {
		t.Errorf("stderr %q", fixture.stderr.String())
	}
}

func TestUninstallNamesWhatItRemovedAndWhatStayed(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")

	fixture.uninstall()

	want := strings.Join([]string{
		"Removed ~/.customcode/outpost with the Outpost and its credential.",
		"Removed what customcode wrote into the Claude Code Config Dir ~/.customcode/claude. customcode did not write these, so they stayed:",
		"  ~/.customcode/claude/.credentials.json",
		"  ~/.customcode/claude/notes.txt",
		"  ~/.customcode/claude/projects",
		"  ~/.customcode/claude/skills",
		"Removed what customcode wrote into the Pi Config Dir ~/.customcode/pi. customcode did not write these, so they stayed:",
		"  ~/.customcode/pi/auth.json",
		"  ~/.customcode/pi/sessions",
		"  ~/.customcode/pi/trust.json",
		"Left the opencode Config Dir ~/.customcode/opencode untouched: it holds no .customcode-manifest.json, the list of what customcode wrote into it.",
		"Removed what customcode wrote into the Codex Config Dir ~/.customcode/codex. customcode did not write these, so they stayed:",
		"  ~/.customcode/codex/auth.json",
		"  ~/.customcode/codex/sessions",
		"  ~/.customcode/codex/skills",
		"  ~/.customcode/codex/state_5.sqlite",
		"Removed what customcode wrote into the Antigravity Config Dir ~/.customcode/antigravity. customcode did not write these, so they stayed:",
		"  ~/.customcode/antigravity/config.json",
		"  ~/.customcode/antigravity/projects",
		"Removed the link ~/.gemini/config.",
		"Put ~/.gemini/config.pre-customcode back as ~/.gemini/config.",
		"~/.gemini/antigravity-cli/settings.json keeps the keys customcode merged into it, because they cannot be told apart from your own edits: statusLine, theme",
		"Removed the systemd user service customcode-outpost.service; stopping it now. Lingering stays as it is.",
		"",
	}, "\n")
	if got := fixture.stdout.String(); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
}

func TestUninstallSwitchesLingeringOffAgainWhenTheInstallSwitchedItOnAndSaysSo(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".customcode/outpost/lingering-switched-on", "")

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}

	fixture.assertOutputHas(t, "Removed the systemd user service customcode-outpost.service; stopping it now. "+
		"Lingering is switched off again for dev: it was off before customcode was installed.")
	if got, want := fixture.calls[len(fixture.calls)-2:], []string{"loginctl disable-linger dev", stopSystemdUnit}; !reflect.DeepEqual(got, want) {
		t.Errorf("last calls %q, want %q", got, want)
	}
}

func TestUninstallLeavesLingeringAloneWhenItWasOnBeforeTheInstallAndSaysSo(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")

	fixture.uninstall()

	fixture.assertOutputHas(t, "Removed the systemd user service customcode-outpost.service; stopping it now. Lingering stays as it is.")
	for _, call := range fixture.calls {
		if strings.Contains(call, "linger") {
			t.Errorf("ran %q although customcode never switched lingering on", call)
		}
	}
}

func TestUninstallThatCannotSwitchLingeringOffPrintsTheCommandThatDoesAndStillStopsTheService(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".customcode/outpost/lingering-switched-on", "")
	fixture.failingCalls["loginctl disable-linger dev"] = true

	exitCode := fixture.uninstall()

	want := "outpost: lingering could not be switched off again for dev; do it with:\n  sudo loginctl disable-linger dev\n"
	if exitCode != 1 || !strings.Contains(fixture.stderr.String(), want) {
		t.Errorf("exit code %d, stderr %q; want 1 and %q", exitCode, fixture.stderr.String(), want)
	}
	if last := fixture.calls[len(fixture.calls)-1]; last != stopSystemdUnit {
		t.Errorf("last call %q, want %q", last, stopSystemdUnit)
	}
}

func TestUninstallNamesOnlyTheCarriedKeysThatAreInTheSettingsFile(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".gemini/antigravity-cli/settings.json", `{"theme":"light","trustedWorkspaces":[]}`)

	fixture.uninstall()

	fixture.assertOutputHas(t, "~/.gemini/antigravity-cli/settings.json keeps the keys customcode merged into it, because they cannot be told apart from your own edits: theme")
}

func TestUninstallKeepsASettingsFileWhoseMergedKeyHoldsAnotherValueByNow(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	changedSince := `{"statusLine": {"command": "my own line"}, "theme": "dark"}`
	fixture.plant(t, ".gemini/antigravity-cli/settings.json", changedSince)

	fixture.uninstall()

	fixture.assertContent(t, ".gemini/antigravity-cli/settings.json", changedSince)
	fixture.assertOutputHas(t, "~/.gemini/antigravity-cli/settings.json keeps the keys customcode merged into it, because they cannot be told apart from your own edits: statusLine, theme")
}

func TestUninstallStopsTheSystemdServiceAsItsLastStepSoItCanRunInsideThatService(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	var filesAtStop []string
	var stdoutAtStop string
	fixture.onCall = func(call string) {
		if call == stopSystemdUnit {
			filesAtStop = fixture.remainingFiles(t)
			stdoutAtStop = fixture.stdout.String()
		}
	}

	exitCode := fixture.uninstall()

	wantCalls := []string{
		"systemctl --user show-environment",
		"systemctl --user disable customcode-outpost.service",
		"systemctl --user daemon-reload",
		stopSystemdUnit,
	}
	if exitCode != 0 || !reflect.DeepEqual(fixture.calls, wantCalls) {
		t.Errorf("exit code %d, calls %v, want %v", exitCode, fixture.calls, wantCalls)
	}
	if !reflect.DeepEqual(filesAtStop, filesLeftAfterUninstall) {
		t.Errorf("files when the service was stopped:\n  %s", strings.Join(filesAtStop, "\n  "))
	}
	if stdoutAtStop == "" || stdoutAtStop != fixture.stdout.String() {
		t.Errorf("output written before the stop %q, in the end %q", stdoutAtStop, fixture.stdout.String())
	}
}

func TestUninstallOnMacOSBootsTheAgentOutAsItsLastStep(t *testing.T) {
	fixture := newUninstallFixture(t, "darwin")
	fixture.failingCalls["launchctl print gui/501/com.customcode.outpost"] = true
	fixture.failingCalls["launchctl print user/501/com.customcode.outpost"] = true
	var filesAtBootout []string
	var stdoutAtBootout string
	fixture.onCall = func(call string) {
		if call == bootoutGUIAgent {
			filesAtBootout = fixture.remainingFiles(t)
			stdoutAtBootout = fixture.stdout.String()
		}
	}

	exitCode := fixture.uninstall()

	if exitCode != 0 || len(fixture.calls) == 0 || fixture.calls[0] != bootoutGUIAgent {
		t.Errorf("exit code %d, calls %v", exitCode, fixture.calls)
	}
	if !reflect.DeepEqual(filesAtBootout, filesLeftAfterUninstall) {
		t.Errorf("files when the agent was booted out:\n  %s", strings.Join(filesAtBootout, "\n  "))
	}
	if stdoutAtBootout != fixture.stdout.String() {
		t.Errorf("output written before the bootout %q, in the end %q", stdoutAtBootout, fixture.stdout.String())
	}
	fixture.assertGone(t, plistInHome)
	fixture.assertOutputHas(t, "Removed the LaunchAgent com.customcode.outpost; stopping it now.")
}

func TestUninstallWithoutASupervisorRemovesTheFilesAndSaysAForegroundOutpostKeepsRunning(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.failingCalls["systemctl --user show-environment"] = true

	exitCode := fixture.uninstall()

	if exitCode != 0 || !reflect.DeepEqual(fixture.calls, []string{"systemctl --user show-environment"}) {
		t.Errorf("exit code %d, calls %v", exitCode, fixture.calls)
	}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, filesLeftAfterUninstall) {
		t.Errorf("files left:\n  %s", strings.Join(got, "\n  "))
	}
	fixture.assertOutputHas(t, "No systemd user session or launchd was found, so no service was stopped. An Outpost started in the foreground runs until you stop it.")
}

func TestUninstallTwiceChangesNothingTheSecondTime(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.uninstall()
	fixture.failingCalls["systemctl --user disable customcode-outpost.service"] = true
	fixture.failingCalls[stopSystemdUnit] = true

	exitCode := fixture.uninstall()

	if exitCode != 0 || fixture.stderr.Len() != 0 {
		t.Errorf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, filesLeftAfterUninstall) {
		t.Errorf("files left:\n  %s", strings.Join(got, "\n  "))
	}
	fixture.assertContent(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	for _, unwanted := range []string{"Removed the link", "Put ", "Removed ~/.customcode/outpost", "Removed what customcode wrote"} {
		if strings.Contains(fixture.stdout.String(), unwanted) {
			t.Errorf("the second run claims %q:\n%s", unwanted, fixture.stdout.String())
		}
	}
}

func TestUninstallOnAMachineWhereNothingWasAppliedRemovesTheOutpostAndTheWholeCustomcodeDirectory(t *testing.T) {
	fixture := &uninstallFixture{home: t.TempDir(), operatingOS: "linux", failingCalls: map[string]bool{}}
	fixture.plant(t, ".customcode/outpost/outpost", "#!/bin/sh\n")
	fixture.plant(t, unitInHome, "planted service file\n")

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertGone(t, ".customcode", unitInHome, ".gemini")
}

func TestUninstallLeavesALinkThatPointsSomewhereElseAndTheDirectoryAsideOfIt(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	if err := os.Remove(fixture.path(".gemini/config")); err != nil {
		t.Fatal(err)
	}
	fixture.plant(t, "dotfiles/gemini/AGENTS.md", "my own\n")
	fixture.link(t, ".gemini/config", fixture.path("dotfiles/gemini"))

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertContent(t, ".gemini/config/AGENTS.md", "my own\n")
	fixture.assertContent(t, ".gemini/config.pre-customcode/AGENTS.md", "from before customcode\n")
	fixture.assertOutputHas(t, "~/.gemini/config.pre-customcode stayed where it is, because ~/.gemini/config is not a link customcode made.")
	if strings.Contains(fixture.stdout.String(), "Removed the link") {
		t.Errorf("stdout claims the link was removed:\n%s", fixture.stdout.String())
	}
}

func TestUninstallRemovesALinkWrittenRelativeToItsDirectory(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	if err := os.Remove(fixture.path(".gemini/config")); err != nil {
		t.Fatal(err)
	}
	fixture.link(t, ".gemini/config", "../.customcode/antigravity")

	fixture.uninstall()

	fixture.assertContent(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	fixture.assertOutputHas(t, "Removed the link ~/.gemini/config.")
}

func TestUninstallPutsTheFirstDirectoryBackAndNamesTheLaterOnesItLeaves(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".gemini/config.pre-customcode.2/AGENTS.md", "second\n")
	fixture.plant(t, ".gemini/config.pre-customcode.3/AGENTS.md", "third\n")

	fixture.uninstall()

	fixture.assertContent(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	fixture.assertContent(t, ".gemini/config.pre-customcode.2/AGENTS.md", "second\n")
	fixture.assertContent(t, ".gemini/config.pre-customcode.3/AGENTS.md", "third\n")
	fixture.assertOutputHas(t,
		"These were renamed aside by customcode and stayed:",
		"  ~/.gemini/config.pre-customcode.2",
		"  ~/.gemini/config.pre-customcode.3",
	)
}

func TestUninstallWithoutADirectoryAsideOnlyRemovesTheLink(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	if err := os.RemoveAll(fixture.path(".gemini/config.pre-customcode")); err != nil {
		t.Fatal(err)
	}

	fixture.uninstall()

	fixture.assertGone(t, ".gemini/config")
	fixture.assertContent(t, ".gemini/antigravity-cli/settings.json", mergedSettings)
}

func TestUninstallRemovesAConfigDirThatHoldsNothingButWhatCustomcodeWrote(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".customcode/opencode/.customcode-manifest.json", `{"paths":["opencode.json","CUSTOMCODE.md"]}`)

	fixture.uninstall()

	fixture.assertGone(t, ".customcode/opencode")
	fixture.assertOutputHas(t, "Removed the opencode Config Dir ~/.customcode/opencode.")
}

func TestUninstallLeavesADirectoryWhoseManifestCannotBeReadUntouched(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".customcode/pi/.customcode-manifest.json", "AGENTS.md\n")

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertContent(t, ".customcode/pi/AGENTS.md", "mine\n")
	fixture.assertContent(t, ".customcode/pi/hash", "abc\n")
	fixture.assertContent(t, ".customcode/pi/.customcode-manifest.json", "AGENTS.md\n")
	fixture.assertOutputHas(t, "Left the Pi Config Dir ~/.customcode/pi untouched: it holds no .customcode-manifest.json, the list of what customcode wrote into it.")
}

func TestUninstallIgnoresManifestPathsThatLeaveTheConfigDirOrNameALoginOrADirectory(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.plant(t, ".customcode/pi/.customcode-manifest.json",
		`{"paths":["../../projects/app/main.go","`+fixture.path(projectFileInHome)+`","auth.json","sessions/a.jsonl","sessions","AGENTS.md","gone.md"]}`)

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertGone(t, ".customcode/pi/AGENTS.md")
	fixture.assertContent(t, projectFileInHome, "package main\n")
	fixture.assertContent(t, ".customcode/pi/auth.json", "pi login\n")
	fixture.assertContent(t, ".customcode/pi/sessions/a.jsonl", "pi session\n")
	fixture.assertContent(t, ".customcode/pi/APPEND_SYSTEM.md", "words\n")
}

func TestUninstallRemovesAnAppliedLinkWithoutFollowingIt(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.link(t, ".customcode/opencode/linked", fixture.path("projects/app"))
	fixture.plant(t, ".customcode/opencode/.customcode-manifest.json", `{"paths":["linked/main.go","linked","opencode.json","CUSTOMCODE.md"]}`)

	fixture.uninstall()

	fixture.assertGone(t, ".customcode/opencode")
	fixture.assertContent(t, projectFileInHome, "package main\n")
}

func TestUninstallThatCannotRemoveAFileSaysSoExitsOneAndStillStopsTheService(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes files from a read-only directory")
	}
	fixture := newUninstallFixture(t, "linux")
	lockedDirectory := fixture.path(".customcode/pi")
	if err := os.Chmod(lockedDirectory, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedDirectory, 0o700) })

	exitCode := fixture.uninstall()

	if exitCode != 1 || !strings.Contains(fixture.stderr.String(), "not everything could be removed") || !strings.Contains(fixture.stderr.String(), "AGENTS.md") {
		t.Errorf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	fixture.assertGone(t, ".customcode/outpost", ".customcode/claude/hash", ".customcode/claude/CLAUDE.md")
	if strings.Contains(fixture.stdout.String(), "the Pi Config Dir") {
		t.Errorf("stdout claims the Pi Config Dir was removed:\n%s", fixture.stdout.String())
	}
	if len(fixture.calls) == 0 || fixture.calls[len(fixture.calls)-1] != stopSystemdUnit {
		t.Errorf("calls %v", fixture.calls)
	}
}

const tunnelTornDownLine = "Tore down the Editor Tunnel: its service, its registration and its GitHub login, and the VS Code CLI if customcode downloaded it."

var tunnelCleanupInvocations = []string{"tunnel service uninstall", "tunnel unregister", "tunnel user logout"}

func (fixture *uninstallFixture) withTunnel(t *testing.T, stub codestub.Stub) (logPath string) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	stub.LogPath = filepath.Join(t.TempDir(), "code-stub-argv.log")
	stub.Plant(t, outposttunnel.CLIDirectory(fixture.home))
	codestub.MarkRunning(t, outposttunnel.DataDirectory(fixture.home), "cc-laptop")
	return stub.LogPath
}

func TestUninstallTearsTheEditorTunnelDownBeforeItRemovesTheFilesTheTeardownNeeds(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	logPath := fixture.withTunnel(t, codestub.Stub{})

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	if got := codestub.Invocations(t, logPath, outposttunnel.DataDirectory(fixture.home)); !reflect.DeepEqual(got, tunnelCleanupInvocations) {
		t.Errorf("code was called with %v, want %v", got, tunnelCleanupInvocations)
	}
	fixture.assertGone(t, ".customcode/outpost")
	fixture.assertOutputHas(t, tunnelTornDownLine)
	if got := fixture.remainingFiles(t); !reflect.DeepEqual(got, filesLeftAfterUninstall) {
		t.Errorf("files left:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(filesLeftAfterUninstall, "\n  "))
	}
}

func TestUninstallNeverRunsCodeOnAMachineWhereCustomcodeHoldsNoTunnelState(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	binDirectory := t.TempDir()
	t.Setenv("PATH", binDirectory)
	stub := codestub.Stub{LogPath: filepath.Join(t.TempDir(), "code-stub-argv.log")}
	stub.Plant(t, binDirectory)

	if exitCode := fixture.uninstall(); exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, fixture.stderr.String())
	}
	if got := codestub.Invocations(t, stub.LogPath, outposttunnel.DataDirectory(fixture.home)); len(got) != 0 {
		t.Errorf("code was called with %v on a Machine without a customcode tunnel", got)
	}
	if strings.Contains(fixture.stdout.String(), "Editor Tunnel") {
		t.Errorf("stdout names the Editor Tunnel:\n%s", fixture.stdout.String())
	}
}

func TestUninstallSaysWhenTheTunnelServiceMayHaveStayedAndStillRemovesAndStops(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	fixture.withTunnel(t, codestub.Stub{Uninstall: codestub.Fails})

	if exitCode := fixture.uninstall(); exitCode != 1 {
		t.Fatalf("exit code %d, want 1", exitCode)
	}
	for _, wanted := range []string{"the Editor Tunnel's service may still be installed", codestub.UninstallError} {
		if !strings.Contains(fixture.stderr.String(), wanted) {
			t.Errorf("stderr lacks %q:\n%s", wanted, fixture.stderr.String())
		}
	}
	fixture.assertGone(t, ".customcode/outpost", unitInHome)
	if len(fixture.calls) == 0 || fixture.calls[len(fixture.calls)-1] != stopSystemdUnit {
		t.Errorf("service calls %v, want the stop last", fixture.calls)
	}
}

func TestUninstallSaysWhenTunnelStateIsLeftButNoCodeCLICanRemoveItsService(t *testing.T) {
	fixture := newUninstallFixture(t, "linux")
	t.Setenv("PATH", t.TempDir())
	codestub.MarkRunning(t, outposttunnel.DataDirectory(fixture.home), "cc-laptop")

	if exitCode := fixture.uninstall(); exitCode != 1 {
		t.Fatalf("exit code %d, want 1", exitCode)
	}
	if !strings.Contains(fixture.stderr.String(), "no VS Code CLI was found") {
		t.Errorf("stderr:\n%s", fixture.stderr.String())
	}
	fixture.assertGone(t, ".customcode/outpost")
}
