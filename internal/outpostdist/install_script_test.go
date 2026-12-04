package outpostdist_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	serverURL = "https://customcode.example.com"
	fakeUname = "#!/bin/sh\ncase \"$1\" in -s) echo \"$FAKE_SYSTEM\" ;; -m) echo \"$FAKE_MACHINE\" ;; esac\n"
	fakeCurl  = "#!/bin/sh\necho \"$*\" >> \"$CALLS/curl\"\n" +
		"while [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then target=$2; fi; shift; done\n" +
		"printf '%s' \"$FAKE_BUILD\" > \"$target\"\nexit \"$FAKE_CURL_EXIT\"\n"
	recordingStub = "#!/bin/sh\necho \"$0 $*\" >> \"$CALLS/outpost\"\n"
)

type scriptRun struct {
	exitCode   int
	stdout     string
	stderr     string
	home       string
	curlCalls  []string
	outpostRun []string
}

func runInstallScript(t *testing.T, system, machine string, arguments ...string) scriptRun {
	t.Helper()
	return runInstallScriptIn(t, t.TempDir(), "0", system, machine, arguments...)
}

func runInstallScriptIn(t *testing.T, home, curlExitCode, system, machine string, arguments ...string) scriptRun {
	t.Helper()
	calls := t.TempDir()
	tools := t.TempDir()
	for name, content := range map[string]string{"uname": fakeUname, "curl": fakeCurl} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("sh", append([]string{"-s", "--"}, arguments...)...)
	command.Stdin = bytes.NewReader(outpostdist.InstallScript())
	command.Env = []string{
		"PATH=" + tools + ":/usr/bin:/bin",
		"HOME=" + home,
		"CALLS=" + calls,
		"FAKE_SYSTEM=" + system,
		"FAKE_MACHINE=" + machine,
		"FAKE_BUILD=" + recordingStub,
		"FAKE_CURL_EXIT=" + curlExitCode,
	}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	run := scriptRun{home: home}
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		run.exitCode = exit.ExitCode()
	}
	run.stdout, run.stderr = stdout.String(), stderr.String()
	run.curlCalls = recordedLines(t, filepath.Join(calls, "curl"))
	run.outpostRun = recordedLines(t, filepath.Join(calls, "outpost"))
	return run
}

func recordedLines(t *testing.T, path string) []string {
	t.Helper()
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

func TestTheScriptDownloadsTheBuildOfItsSystemAndHandsOverToItsInstallStep(t *testing.T) {
	for _, system := range []struct{ kernel, machine, platform string }{
		{"Linux", "x86_64", "linux-amd64"},
		{"Linux", "aarch64", "linux-arm64"},
		{"Linux", "arm64", "linux-arm64"},
		{"Darwin", "x86_64", "darwin-amd64"},
		{"Darwin", "arm64", "darwin-arm64"},
	} {
		run := runInstallScript(t, system.kernel, system.machine, "--token", "one-time-token", "--url", serverURL)

		binary := outpostpath.Binary(run.home)
		if run.exitCode != 0 {
			t.Fatalf("%s %s: exit code %d, stderr %q", system.kernel, system.machine, run.exitCode, run.stderr)
		}
		wantCurl := "-fsS --proto =http,https -o " + binary + ".download " + serverURL + "/outpost/bin/" + system.platform
		if len(run.curlCalls) != 1 || run.curlCalls[0] != wantCurl {
			t.Errorf("%s %s: curl calls %q, want one: %q", system.kernel, system.machine, run.curlCalls, wantCurl)
		}
		wantRun := binary + " install --token one-time-token --url " + serverURL
		if len(run.outpostRun) != 1 || run.outpostRun[0] != wantRun {
			t.Errorf("%s %s: Outpost runs %q, want one: %q", system.kernel, system.machine, run.outpostRun, wantRun)
		}
		if _, err := os.Stat(binary + ".download"); !os.IsNotExist(err) {
			t.Errorf("%s %s: the download was left beside the binary", system.kernel, system.machine)
		}
	}
}

func TestTheScriptRefusesAnUnsupportedSystemWithOneLineAndFetchesNothing(t *testing.T) {
	for _, system := range []struct{ kernel, machine, line string }{
		{"FreeBSD", "amd64", "customcode: unsupported system FreeBSD amd64 (supported: Linux and macOS on x86_64 or arm64)\n"},
		{"Linux", "riscv64", "customcode: unsupported system Linux riscv64 (supported: Linux and macOS on x86_64 or arm64)\n"},
		{"MINGW64_NT-10.0", "x86_64", "customcode: unsupported system MINGW64_NT-10.0 x86_64 (supported: Linux and macOS on x86_64 or arm64)\n"},
	} {
		run := runInstallScript(t, system.kernel, system.machine, "--token", "one-time-token", "--url", serverURL)

		if run.exitCode != 1 || run.stderr != system.line || run.stdout != "" {
			t.Errorf("%s %s: exit code %d, stdout %q, stderr %q; want 1 and only %q",
				system.kernel, system.machine, run.exitCode, run.stdout, run.stderr, system.line)
		}
		if len(run.curlCalls) != 0 || len(run.outpostRun) != 0 {
			t.Errorf("%s %s: curl calls %q, Outpost runs %q; want none", system.kernel, system.machine, run.curlCalls, run.outpostRun)
		}
	}
}

func TestTheScriptNeedsATokenAndAURL(t *testing.T) {
	usage := "usage: install.sh --token <token> --url <customcode-url>\n"
	for _, arguments := range [][]string{
		nil,
		{"--token", "one-time-token"},
		{"--url", serverURL},
		{"--token", "one-time-token", "--url"},
		{"--token", "one-time-token", "--url", serverURL, "--force"},
	} {
		run := runInstallScript(t, "Linux", "x86_64", arguments...)

		if run.exitCode != 2 || run.stderr != usage {
			t.Errorf("%q: exit code %d, stderr %q; want 2 and %q", arguments, run.exitCode, run.stderr, usage)
		}
		if len(run.curlCalls) != 0 {
			t.Errorf("%q: curl calls %q, want none", arguments, run.curlCalls)
		}
	}
}

func TestATrailingSlashOfTheURLIsDropped(t *testing.T) {
	run := runInstallScript(t, "Linux", "x86_64", "--token", "one-time-token", "--url", serverURL+"/")

	if len(run.curlCalls) != 1 || !strings.HasSuffix(run.curlCalls[0], " "+serverURL+"/outpost/bin/linux-amd64") {
		t.Errorf("curl calls %q, want the build under %s", run.curlCalls, serverURL)
	}
	if len(run.outpostRun) != 1 || !strings.HasSuffix(run.outpostRun[0], " --url "+serverURL) {
		t.Errorf("Outpost runs %q, want --url %s", run.outpostRun, serverURL)
	}
}

func TestTheInstalledBinaryIsTheDownloadedBuildAndExecutable(t *testing.T) {
	run := runInstallScript(t, "Linux", "x86_64", "--token", "one-time-token", "--url", serverURL)

	binary := outpostpath.Binary(run.home)
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != recordingStub {
		t.Errorf("installed binary = %q, want the downloaded bytes", content)
	}
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Errorf("mode of the binary = %o, want 755", info.Mode().Perm())
	}
}

func TestAFailedDownloadLeavesAnInstalledBinaryInPlaceAndRunsNothing(t *testing.T) {
	home := t.TempDir()
	binary := outpostpath.Binary(home)
	if err := os.MkdirAll(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("the build installed earlier"), 0o700); err != nil {
		t.Fatal(err)
	}

	run := runInstallScriptIn(t, home, "22", "Linux", "x86_64", "--token", "one-time-token", "--url", serverURL)

	if run.exitCode != 22 || len(run.outpostRun) != 0 {
		t.Errorf("exit code %d, Outpost runs %q; want 22 and none", run.exitCode, run.outpostRun)
	}
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "the build installed earlier" {
		t.Errorf("installed binary = %q, want it untouched", content)
	}
	if _, err := os.Stat(binary + ".download"); !os.IsNotExist(err) {
		t.Error("the failed download was left beside the binary")
	}
}

func TestTheScriptNamesNoHostOfItsOwnAndFollowsNoRedirect(t *testing.T) {
	script := string(outpostdist.InstallScript())
	for _, forbidden := range []string{"http://", "https://", "wget", "-L", "--location"} {
		if strings.Contains(script, forbidden) {
			t.Errorf("the script contains %q", forbidden)
		}
	}
	if count := strings.Count(script, "curl "); count != 1 {
		t.Errorf("the script calls curl %d times, want once", count)
	}
}
