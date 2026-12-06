package repocheck_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/creack/pty"

	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	installRepository  = "https://github.com/sspross/customcode-go"
	installedBinary    = "/usr/local/bin/customcode"
	installSetupLink   = "http://localhost:8000/accounts/setup/one-time-token"
	installServerBuild = "the server build of this release\n"
	installCLIFlags    = " --data-dir /var/lib/customcode --port 8000"

	standInSudo = `#!/bin/sh
echo "sudo $*" >> "$CALLS/log"
case "$*" in
*" setup-link "*)
	if [ -n "$FAKE_ACCOUNT_EXISTS" ]; then
		echo "customcode setup-link: an account exists already" >&2
		exit 1
	fi
	echo "$FAKE_SETUP_LINK"
	;;
*" enroll-command "*) echo "echo \"enrolled as \$(id -un)\" >> $CALLS/log" ;;
*" tailscale "*) exit "${FAKE_TAILSCALE_EXIT:-0}" ;;
esac
`
	standInCurl = `#!/bin/sh
echo "curl $*" >> "$CALLS/log"
target=""
for argument in "$@"; do url=$argument; done
while [ $# -gt 0 ]; do
	if [ "$1" = -o ]; then target=$2; fi
	shift
done
case "$url" in
*/releases/latest) printf '%s' "$FAKE_LATEST_LOCATION" ;;
*/releases/download/*) cp "$RELEASES/${url#*/releases/download/}" "$target" ;;
esac
`
	standInSystemctl = `#!/bin/sh
echo "systemctl $*" >> "$CALLS/log"
if [ -n "$FAKE_NO_SYSTEMD" ]; then
	echo "System has not been booted with systemd as init system (PID 1). Can't operate." >&2
	exit 1
fi
echo "$FAKE_UNIT_ENVIRONMENT"
`
	standInID = `#!/bin/sh
case "$*" in
-u) echo 1000 ;;
-un) echo tester ;;
"-u customcode")
	[ -n "$FAKE_SERVICE_USER" ] || exit 1
	echo 999
	;;
*) exit 1 ;;
esac
`
	standInUname = `#!/bin/sh
case "$1" in
-s) echo "${FAKE_SYSTEM:-Linux}" ;;
-m) echo x86_64 ;;
-n) echo server ;;
esac
`
	standInTailscale = "#!/bin/sh\necho \"tailscale $*\" >> \"$CALLS/log\"\n"
)

var harmlessProgramsTheInstallScriptMayRun = []string{
	"sh", "cat", "tr", "sed", "tail", "cut", "awk", "mktemp", "rm", "sleep", "grep", "sha256sum", "cp",
}

type installHost struct {
	tools       string
	calls       string
	releases    string
	environment map[string]string
}

type installRun struct {
	exitCode int
	stdout   string
	stderr   string
	terminal string
	calls    []string
}

func newInstallHost(t *testing.T) *installHost {
	t.Helper()
	host := &installHost{
		tools:    t.TempDir(),
		calls:    t.TempDir(),
		releases: t.TempDir(),
		environment: map[string]string{
			"FAKE_LATEST_LOCATION": installRepository + "/releases/tag/v1.2.3",
			"FAKE_SETUP_LINK":      installSetupLink,
		},
	}
	for name, content := range map[string]string{
		"sudo": standInSudo, "curl": standInCurl, "systemctl": standInSystemctl, "id": standInID, "uname": standInUname,
	} {
		host.addProgram(t, name, content)
	}
	for _, name := range harmlessProgramsTheInstallScriptMayRun {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(host.tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	host.publish(t, "1.2.3", installServerBuild)
	return host
}

func (host *installHost) addProgram(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(host.tools, name), []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (host *installHost) publish(t *testing.T, version, build string) {
	t.Helper()
	directory := filepath.Join(host.releases, "v"+version)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(build))
	checksums := hex.EncodeToString(sum[:]) + "  customcode-linux-amd64\n"
	for name, content := range map[string]string{"customcode-linux-amd64": build, "SHA256SUMS": checksums} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (host *installHost) tamperWith(t *testing.T, version string) {
	t.Helper()
	path := filepath.Join(host.releases, "v"+version, "customcode-linux-amd64")
	if err := os.WriteFile(path, []byte("another build\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (host *installHost) command(t *testing.T, arguments ...string) *exec.Cmd {
	t.Helper()
	script := filepath.Join(repositoryRoot(t), "scripts", "install.sh")
	command := exec.Command(filepath.Join(host.tools, "sh"), append([]string{script}, arguments...)...)
	command.Env = []string{"PATH=" + host.tools, "CALLS=" + host.calls, "RELEASES=" + host.releases}
	for name, value := range host.environment {
		command.Env = append(command.Env, name+"="+value)
	}
	return command
}

func (host *installHost) finish(t *testing.T, command *exec.Cmd) installRun {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	run := installRun{}
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		run.exitCode = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	run.calls = recordedInstallCalls(t, host.calls)
	return run
}

func (host *installHost) runWithoutTerminal(t *testing.T, arguments ...string) installRun {
	t.Helper()
	command := host.command(t, arguments...)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return host.finish(t, command)
}

func (host *installHost) runOnTerminal(t *testing.T, typed string, arguments ...string) installRun {
	t.Helper()
	terminal, line, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = terminal.Close() }()
	shown := make(chan string)
	go func() {
		output, _ := io.ReadAll(terminal)
		shown <- string(output)
	}()
	if _, err := terminal.WriteString(typed); err != nil {
		t.Fatal(err)
	}
	command := host.command(t, arguments...)
	command.ExtraFiles = []*os.File{line}
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 3}
	run := host.finish(t, command)
	_ = line.Close()
	run.terminal = <-shown
	return run
}

func recordedInstallCalls(t *testing.T, directory string) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(directory, "log"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

func callsStartingWith(calls []string, prefix string) []string {
	var matching []string
	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			matching = append(matching, call)
		}
	}
	return matching
}

func requireInstallSucceeded(t *testing.T, run installRun) {
	t.Helper()
	if run.exitCode != 0 {
		t.Fatalf("exit code %d\nstdout: %s\nstderr: %s\ncalls: %q", run.exitCode, run.stdout, run.stderr, run.calls)
	}
}

func TestTheInstallScriptStopsBeforeAnySudoWhenTheDownloadDoesNotMatchItsChecksum(t *testing.T) {
	host := newInstallHost(t)
	host.tamperWith(t, "1.2.3")

	run := host.runWithoutTerminal(t)

	if run.exitCode != 1 {
		t.Fatalf("exit code %d, want 1\nstdout: %s\nstderr: %s", run.exitCode, run.stdout, run.stderr)
	}
	if !strings.Contains(run.stderr, "checksum mismatch for customcode-linux-amd64 of release 1.2.3") ||
		!strings.Contains(run.stderr, "nothing was installed") {
		t.Errorf("stderr does not name the mismatch: %q", run.stderr)
	}
	if sudoCalls := callsStartingWith(run.calls, "sudo "); len(sudoCalls) != 0 {
		t.Errorf("sudo ran after a checksum mismatch: %q", sudoCalls)
	}
	if strings.Contains(run.stdout, "sudo") {
		t.Errorf("the sudo actions were announced after a checksum mismatch: %q", run.stdout)
	}
}

func TestTheInstallScriptDownloadsTheLatestStableReleaseFromTheReleaseHostOnly(t *testing.T) {
	host := newInstallHost(t)

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	var urls []string
	for _, call := range callsStartingWith(run.calls, "curl ") {
		url := call[strings.LastIndex(call, " ")+1:]
		if !strings.HasPrefix(url, "http://127.0.0.1:8000/") {
			urls = append(urls, url)
		}
	}
	want := []string{
		installRepository + "/releases/latest",
		installRepository + "/releases/download/v1.2.3/customcode-linux-amd64",
		installRepository + "/releases/download/v1.2.3/SHA256SUMS",
	}
	if !slices.Equal(urls, want) {
		t.Errorf("fetched %q, want %q", urls, want)
	}
	for _, call := range callsStartingWith(run.calls, "curl ") {
		if strings.Contains(call, "github.com") && !strings.Contains(call, "--proto =https") {
			t.Errorf("a download is not held to https: %q", call)
		}
	}
}

func TestTheInstallScriptAnnouncesItsThreeSudoActionsAndThenDoesExactlyThem(t *testing.T) {
	host := newInstallHost(t)

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	for _, line := range []string{
		"This needs sudo for three things:",
		"  1. the binary /usr/local/bin/customcode",
		"  2. the system user customcode with its data directory /var/lib/customcode",
		"  3. the systemd unit /etc/systemd/system/customcode.service, enabled and started",
	} {
		if !strings.Contains(run.stdout, line+"\n") {
			t.Errorf("stdout lacks %q:\n%s", line, run.stdout)
		}
	}
	var privileged []string
	for _, call := range callsStartingWith(run.calls, "sudo ") {
		if !strings.HasPrefix(call, "sudo -u customcode ") {
			words := strings.Fields(call)
			for index, word := range words {
				if strings.HasPrefix(word, "/tmp/") || strings.HasPrefix(word, os.TempDir()) {
					words[index] = "<work>/" + filepath.Base(word)
				}
			}
			privileged = append(privileged, strings.Join(words, " "))
		}
	}
	want := []string{
		"sudo install -m 0755 -o root -g root <work>/customcode-linux-amd64 /usr/local/bin/customcode.new",
		"sudo mv -f /usr/local/bin/customcode.new /usr/local/bin/customcode",
		"sudo useradd --system --user-group --home-dir /var/lib/customcode --no-create-home --shell /usr/sbin/nologin customcode",
		"sudo install -d -m 0750 -o customcode -g customcode /var/lib/customcode",
		"sudo install -m 0644 -o root -g root <work>/customcode.service /etc/systemd/system/customcode.service",
		"sudo systemctl daemon-reload",
		"sudo systemctl enable --quiet customcode.service",
		"sudo systemctl restart customcode.service",
	}
	if !slices.Equal(privileged, want) {
		t.Errorf("privileged calls:\n%s\nwant:\n%s", strings.Join(privileged, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheInstallScriptEndsWithTheSSHForwardLineAndTheSetupLinkWhileTheURLIsUnset(t *testing.T) {
	host := newInstallHost(t)

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	want := "  ssh -L 8000:localhost:8000 tester@server\n" +
		"Then create your account with this setup link:\n  " + installSetupLink + "\n"
	if !strings.HasSuffix(run.stdout, want) {
		t.Errorf("stdout does not end with the forward line and the setup link:\n%s", run.stdout)
	}
	if !slices.Contains(run.calls, "sudo -u customcode "+installedBinary+" setup-link"+installCLIFlags) {
		t.Errorf("the setup link was not asked for as the service user: %q", run.calls)
	}
}

func TestTheInstallScriptPrintsNoForwardLineOnceTheURLIsSet(t *testing.T) {
	host := newInstallHost(t)
	host.environment["FAKE_SETUP_LINK"] = "https://customcode.example.com/accounts/setup/one-time-token"

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	if strings.Contains(run.stdout, "ssh -L") {
		t.Errorf("a forward line was printed for a server with a URL:\n%s", run.stdout)
	}
	if !strings.HasSuffix(run.stdout, "  https://customcode.example.com/accounts/setup/one-time-token\n") {
		t.Errorf("stdout does not end with the setup link:\n%s", run.stdout)
	}
}

func TestTheInstallScriptPrintsNoSetupLinkOnceAnAccountExists(t *testing.T) {
	host := newInstallHost(t)
	host.environment["FAKE_ACCOUNT_EXISTS"] = "yes"

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	if strings.Contains(run.stdout, "setup link") || strings.Contains(run.stderr, "account exists") {
		t.Errorf("an installed server with an account still talks about a setup link:\n%s\n%s", run.stdout, run.stderr)
	}
}

func TestWithoutATerminalTheInstallScriptSkipsHostEnrollmentAndPrintsTheCommand(t *testing.T) {
	host := newInstallHost(t)

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	want := "  sudo -u customcode /usr/local/bin/customcode enroll-command --data-dir /var/lib/customcode | sh\n"
	if !strings.Contains(run.stdout, "this host was not enrolled as a Machine") || !strings.Contains(run.stdout, want) {
		t.Errorf("stdout does not say the step was skipped and how to run it:\n%s", run.stdout)
	}
	for _, call := range run.calls {
		if strings.Contains(call, "enroll-command") || strings.HasPrefix(call, "enrolled") {
			t.Errorf("enrollment ran without a terminal: %q", call)
		}
	}
}

func TestAnsweringYesEnrollsThisHostByRunningThePrintedCommandAsTheInvokingUser(t *testing.T) {
	for _, typed := range []string{"\n", "y\n"} {
		host := newInstallHost(t)

		run := host.runOnTerminal(t, typed)

		requireInstallSucceeded(t, run)
		if !strings.Contains(run.terminal, "Enroll this host as your first Machine? [Y/n] ") {
			t.Errorf("typed %q: the question was not asked on the terminal: %q", typed, run.terminal)
		}
		asked := "sudo -u customcode " + installedBinary + " enroll-command" + installCLIFlags + " --url http://localhost:8000"
		position := slices.Index(run.calls, asked)
		if position < 0 || len(run.calls) <= position+1 || run.calls[position+1] != "enrolled as tester" {
			t.Errorf("typed %q: the enroll command was not printed by the service user and run by the invoking one: %q", typed, run.calls)
		}
		if !strings.Contains(run.stdout, "This host is enrolled as a Machine; its Outpost runs as tester.\n") {
			t.Errorf("typed %q: stdout does not confirm the enrollment:\n%s", typed, run.stdout)
		}
	}
}

func TestAnsweringNoLeavesThisHostUnenrolled(t *testing.T) {
	host := newInstallHost(t)

	run := host.runOnTerminal(t, "n\n")

	requireInstallSucceeded(t, run)
	for _, call := range run.calls {
		if strings.Contains(call, "enroll-command") || strings.HasPrefix(call, "enrolled") {
			t.Errorf("enrollment ran after a no: %q", call)
		}
	}
}

func TestAPreReleaseIsInstalledOnlyWhenPinned(t *testing.T) {
	host := newInstallHost(t)
	host.publish(t, "1.3.0-rc.1", installServerBuild)

	pinned := host.runWithoutTerminal(t, "--version", "v1.3.0-rc.1")

	requireInstallSucceeded(t, pinned)
	if asked := callsStartingWith(pinned.calls, "curl -fsS --proto =https -o /dev/null -w"); len(asked) != 0 {
		t.Errorf("a pinned run asked for the latest release: %q", asked)
	}
	if !strings.Contains(pinned.stdout, "customcode 1.3.0-rc.1 for linux-amd64") {
		t.Errorf("the pinned pre-release was not installed:\n%s", pinned.stdout)
	}

	host = newInstallHost(t)
	host.publish(t, "1.3.0-rc.1", installServerBuild)
	host.environment["FAKE_LATEST_LOCATION"] = installRepository + "/releases/tag/v1.3.0-rc.1"

	unpinned := host.runWithoutTerminal(t)

	if unpinned.exitCode != 1 || !strings.Contains(unpinned.stderr, "is a pre-release") {
		t.Errorf("exit code %d, stderr %q: a pre-release was taken without a pin", unpinned.exitCode, unpinned.stderr)
	}
	if sudoCalls := callsStartingWith(unpinned.calls, "sudo "); len(sudoCalls) != 0 {
		t.Errorf("sudo ran for an unpinned pre-release: %q", sudoCalls)
	}
}

func TestTheInstallScriptStopsWhenThereIsNoStableRelease(t *testing.T) {
	host := newInstallHost(t)
	host.environment["FAKE_LATEST_LOCATION"] = installRepository + "/releases"

	run := host.runWithoutTerminal(t)

	if run.exitCode != 1 || !strings.Contains(run.stderr, "there is no stable release") {
		t.Errorf("exit code %d, stderr %q", run.exitCode, run.stderr)
	}
}

func TestTheTailscaleCommandIsShownFirstAndRunAsRootOnlyAfterAYes(t *testing.T) {
	shown := "  sudo /usr/local/bin/customcode tailscale --data-dir /var/lib/customcode --port 8000 --yes\n"
	asRoot := "sudo " + installedBinary + " tailscale --data-dir /var/lib/customcode --port 8000 --yes"

	host := newInstallHost(t)
	host.addProgram(t, "tailscale", standInTailscale)
	accepted := host.runOnTerminal(t, "y\nn\n")

	requireInstallSucceeded(t, accepted)
	if !strings.Contains(accepted.stdout, shown) || !strings.Contains(accepted.terminal, "Run it now? [y/N] ") {
		t.Errorf("the command was not shown and asked about:\n%s\n%q", accepted.stdout, accepted.terminal)
	}
	position := slices.Index(accepted.calls, asRoot)
	if position < 0 || len(accepted.calls) <= position+1 || accepted.calls[position+1] != "sudo systemctl restart customcode.service" {
		t.Errorf("the command did not run as root followed by a restart: %q", accepted.calls)
	}

	for _, typed := range []string{"\nn\n", "n\nn\n"} {
		host = newInstallHost(t)
		host.addProgram(t, "tailscale", standInTailscale)
		declined := host.runOnTerminal(t, typed)

		requireInstallSucceeded(t, declined)
		if slices.Contains(declined.calls, asRoot) {
			t.Errorf("typed %q: the command ran without a yes: %q", typed, declined.calls)
		}
	}

	host = newInstallHost(t)
	withoutTailscale := host.runOnTerminal(t, "n\n")

	requireInstallSucceeded(t, withoutTailscale)
	if strings.Contains(withoutTailscale.stdout, "tailscale") {
		t.Errorf("a host without the program was offered the command:\n%s", withoutTailscale.stdout)
	}
}

func TestATailscaleCommandThatDidNotFinishLeavesTheInstallDoneAndNamesTheCommandToRunAgain(t *testing.T) {
	host := newInstallHost(t)
	host.addProgram(t, "tailscale", standInTailscale)
	host.environment["FAKE_TAILSCALE_EXIT"] = "1"

	run := host.runOnTerminal(t, "y\nn\n")

	requireInstallSucceeded(t, run)
	want := "The URL was left unset. If a link was printed above, open it and allow what it asks for, then run:\n" +
		"  sudo /usr/local/bin/customcode tailscale --data-dir /var/lib/customcode --port 8000 --yes\n" +
		"  sudo systemctl restart customcode.service\n"
	if !strings.Contains(run.stdout, want) {
		t.Errorf("the output does not say how to finish:\n%s\nwant it to hold:\n%s", run.stdout, want)
	}
}

func TestWithoutATerminalTheTailscaleCommandIsPrintedAndNotRun(t *testing.T) {
	host := newInstallHost(t)
	host.addProgram(t, "tailscale", standInTailscale)

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	if !strings.Contains(run.stdout, "  sudo /usr/local/bin/customcode tailscale --data-dir /var/lib/customcode --port 8000 --yes\n") {
		t.Errorf("the command was not printed:\n%s", run.stdout)
	}
	for _, call := range run.calls {
		if strings.Contains(call, " tailscale ") {
			t.Errorf("the command ran without a terminal: %q", call)
		}
	}
}

func TestTheInstallScriptUsesThePortAndTheURLTheUnitWasGiven(t *testing.T) {
	host := newInstallHost(t)
	host.environment["FAKE_UNIT_ENVIRONMENT"] = "CUSTOMCODE_DATA_DIR=/var/lib/customcode CUSTOMCODE_PORT=9000 CUSTOMCODE_URL=https://customcode.example.com"

	run := host.runWithoutTerminal(t)

	requireInstallSucceeded(t, run)
	if !slices.Contains(run.calls, "curl -fsS -o /dev/null http://127.0.0.1:9000/healthz") {
		t.Errorf("the server was not awaited on its own port: %q", run.calls)
	}
	want := "sudo -u customcode " + installedBinary + " setup-link --data-dir /var/lib/customcode --port 9000 --url https://customcode.example.com"
	if !slices.Contains(run.calls, want) {
		t.Errorf("the setup link was not asked for with the unit's settings: %q", run.calls)
	}
}

func TestTheInstallScriptRefusesAHostItCannotServeBeforeDownloadingAnything(t *testing.T) {
	for name, refusal := range map[string]struct{ variable, value, message string }{
		"not Linux":  {"FAKE_SYSTEM", "Darwin", "this script installs on Linux with systemd; the server does not run on Darwin"},
		"no systemd": {"FAKE_NO_SYSTEMD", "yes", "systemd does not run this host"},
	} {
		host := newInstallHost(t)
		host.environment[refusal.variable] = refusal.value

		run := host.runWithoutTerminal(t)

		if run.exitCode != 1 || !strings.Contains(run.stderr, refusal.message) {
			t.Errorf("%s: exit code %d, stderr %q", name, run.exitCode, run.stderr)
		}
		if fetched := callsStartingWith(run.calls, "curl "); len(fetched) != 0 {
			t.Errorf("%s: something was downloaded: %q", name, fetched)
		}
	}
}

func TestEveryAddressInTheInstallScriptIsOnAHostTheOutboundPageListsForIt(t *testing.T) {
	var listed []string
	for _, connection := range outbound.Connections {
		if connection.Program == outbound.InstallScript {
			listed = append(listed, connection.Hosts...)
		}
	}
	script, err := os.ReadFile(filepath.Join(repositoryRoot(t), "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	hosts := regexp.MustCompile(`https?://([^/"'$ ]+)`).FindAllStringSubmatch(string(script), -1)
	if len(hosts) == 0 {
		t.Fatal("the install script names no address")
	}
	for _, match := range hosts {
		host := match[1]
		if strings.HasPrefix(host, "127.0.0.1:") || strings.HasPrefix(host, "localhost:") {
			continue
		}
		if !slices.Contains(listed, host) {
			t.Errorf("the install script names %s, which the outbound list does not give the install script: %q", host, listed)
		}
	}
	if !strings.Contains(string(script), "\nrepository="+installRepository+"\n") {
		t.Errorf("the install script does not download from %s", installRepository)
	}
}
