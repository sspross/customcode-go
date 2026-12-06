package repocheck_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	standInOutpost = `#!/bin/sh
echo "outpost $*" >> "$CALLS/log"
exit "${FAKE_OUTPOST_EXIT:-0}"
`
	outpostUninstallCall = "outpost " + outpostpath.UninstallSubcommand
)

var privilegedCallsOfAnUninstall = []string{
	"sudo systemctl disable --quiet --now customcode.service",
	"sudo rm -f /etc/systemd/system/customcode.service",
	"sudo rm -rf /etc/systemd/system/customcode.service.d",
	"sudo systemctl daemon-reload",
	"sudo rm -f /usr/local/bin/customcode",
	"sudo userdel customcode",
	"sudo rm -rf /var/lib/customcode",
}

func newInstalledHost(t *testing.T) *installHost {
	t.Helper()
	host := newInstallHost(t)
	home := t.TempDir()
	outpost := outpostpath.Binary(home)
	if err := os.MkdirAll(filepath.Dir(outpost), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outpost, []byte(standInOutpost), 0o700); err != nil {
		t.Fatal(err)
	}
	host.environment["HOME"] = home
	host.environment["FAKE_SERVICE_USER"] = "yes"
	return host
}

func callsThatChangeTheHost(calls []string) []string {
	var changing []string
	for _, call := range calls {
		if strings.HasPrefix(call, "sudo ") || strings.HasPrefix(call, "outpost ") {
			changing = append(changing, call)
		}
	}
	return changing
}

func TestUninstallRemovesTheOutpostOfTheInvokingUserFirstAndThenExactlyWhatTheInstallMade(t *testing.T) {
	host := newInstalledHost(t)

	run := host.runWithoutTerminal(t, "--uninstall", "--yes")

	requireInstallSucceeded(t, run)
	for _, line := range []string{
		"This removes customcode from this host, the server with sudo:",
		"  - the Outpost of tester, with its service and what customcode wrote into this home",
		"  - the systemd unit /etc/systemd/system/customcode.service with its drop-ins",
		"  - the binary /usr/local/bin/customcode",
		"  - the system user customcode and its data directory /var/lib/customcode: the database",
		"customcode is removed from this host.",
		"  ~/.customcode/outpost/outpost uninstall",
	} {
		if !strings.Contains(run.stdout, line+"\n") {
			t.Errorf("stdout lacks %q:\n%s", line, run.stdout)
		}
	}
	want := append([]string{outpostUninstallCall}, privilegedCallsOfAnUninstall...)
	if got := callsThatChangeTheHost(run.calls); !slices.Equal(got, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if fetched := callsStartingWith(run.calls, "curl "); len(fetched) != 0 {
		t.Errorf("an uninstall downloaded something: %q", fetched)
	}
}

func TestUninstallWithoutAnOutpostInThisHomeRemovesTheServerOnly(t *testing.T) {
	host := newInstalledHost(t)
	host.environment["HOME"] = t.TempDir()

	run := host.runWithoutTerminal(t, "--uninstall", "--yes")

	requireInstallSucceeded(t, run)
	if strings.Contains(run.stdout, "the Outpost of") {
		t.Errorf("an Outpost was announced although this home holds none:\n%s", run.stdout)
	}
	if got := callsThatChangeTheHost(run.calls); !slices.Equal(got, privilegedCallsOfAnUninstall) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(privilegedCallsOfAnUninstall, "\n"))
	}
}

func TestUninstallAsksOnTheTerminalAndRemovesNothingUnlessTheAnswerIsYes(t *testing.T) {
	for typed, removes := range map[string]bool{"\n": false, "n\n": false, "y\n": true} {
		host := newInstalledHost(t)

		run := host.runOnTerminal(t, typed, "--uninstall")

		requireInstallSucceeded(t, run)
		if !strings.Contains(run.terminal, "Remove all of it? [y/N] ") {
			t.Errorf("typed %q: the question was not asked on the terminal: %q", typed, run.terminal)
		}
		changing := callsThatChangeTheHost(run.calls)
		if removes && len(changing) != len(privilegedCallsOfAnUninstall)+1 {
			t.Errorf("typed %q: calls %q, want the Outpost's uninstall and %q", typed, changing, privilegedCallsOfAnUninstall)
		}
		if !removes && (len(changing) != 0 || !strings.Contains(run.stdout, "Nothing was removed.\n")) {
			t.Errorf("typed %q: calls %q, stdout:\n%s", typed, changing, run.stdout)
		}
	}
}

func TestUninstallWithoutATerminalRemovesNothingUnlessYesIsPassed(t *testing.T) {
	host := newInstalledHost(t)

	run := host.runWithoutTerminal(t, "--uninstall")

	if run.exitCode != 1 || !strings.Contains(run.stderr, "pass --yes to remove without the question") {
		t.Errorf("exit code %d, stderr %q", run.exitCode, run.stderr)
	}
	if changing := callsThatChangeTheHost(run.calls); len(changing) != 0 {
		t.Errorf("something was removed without an answer: %q", changing)
	}
}

func TestUninstallLeavesTheServerWhenTheOutpostCouldNotBeRemoved(t *testing.T) {
	host := newInstalledHost(t)
	host.environment["FAKE_OUTPOST_EXIT"] = "1"

	run := host.runWithoutTerminal(t, "--uninstall", "--yes")

	if run.exitCode != 1 || !strings.Contains(run.stderr, "the server was left as it is") {
		t.Errorf("exit code %d, stderr %q", run.exitCode, run.stderr)
	}
	if got := callsThatChangeTheHost(run.calls); !slices.Equal(got, []string{outpostUninstallCall}) {
		t.Errorf("calls %q, want the Outpost's uninstall only", got)
	}
}

func TestUninstallNamesTheCommandThatSwitchesTheProxyOffOnAHostWithTailscale(t *testing.T) {
	host := newInstalledHost(t)
	host.addProgram(t, "tailscale", standInTailscale)

	run := host.runWithoutTerminal(t, "--uninstall", "--yes")

	requireInstallSucceeded(t, run)
	if !strings.Contains(run.stdout, "  sudo tailscale serve --https=443 off\n") {
		t.Errorf("stdout does not name the command:\n%s", run.stdout)
	}
	if ran := callsStartingWith(run.calls, "tailscale "); len(ran) != 0 {
		t.Errorf("the uninstall ran tailscale itself: %q", ran)
	}
}

func TestTheInstallScriptRefusesFlagsThatDoNotBelongTogether(t *testing.T) {
	for _, arguments := range [][]string{
		{"--uninstall", "--version", "1.2.3"},
		{"--yes"},
		{"--version", "1.2.3", "--yes"},
		{"--remove"},
	} {
		host := newInstalledHost(t)

		run := host.runWithoutTerminal(t, arguments...)

		if run.exitCode != 2 || !strings.Contains(run.stderr, "install.sh --uninstall [--yes]") {
			t.Errorf("%q: exit code %d, stderr %q", arguments, run.exitCode, run.stderr)
		}
		if len(run.calls) != 0 {
			t.Errorf("%q: the script ran %q before refusing", arguments, run.calls)
		}
	}
}

func TestTheInstallScriptFindsTheOutpostWhereTheEnrollmentPutsIt(t *testing.T) {
	if got, want := installScriptFact(t, "outpost_binary_in_home"), strings.TrimPrefix(outpostpath.BinaryTilde, "~/"); got != want {
		t.Errorf("scripts/install.sh looks for the Outpost at ~/%s, the enrollment installs it at ~/%s", got, want)
	}
}
