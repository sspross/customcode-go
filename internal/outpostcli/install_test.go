package outpostcli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostservice"
)

var errServiceCommandFailed = errors.New("exit status 1")

type installFixture struct {
	home         string
	operatingOS  string
	failingCalls map[string]bool
	outputs      map[string]string
	calls        []string
	enrollments  int
	enrollStatus int
	serverURL    string
}

func newInstallFixture(t *testing.T, operatingSystem string) *installFixture {
	t.Helper()
	fixture := &installFixture{
		home:         t.TempDir(),
		operatingOS:  operatingSystem,
		failingCalls: map[string]bool{},
		outputs:      map[string]string{"loginctl show-user dev --property=Linger": "Linger=yes\n"},
		enrollStatus: http.StatusCreated,
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixture.enrollments++
		writer.WriteHeader(fixture.enrollStatus)
		if fixture.enrollStatus != http.StatusCreated {
			_, _ = io.WriteString(writer, `{"detail":"This enroll token is used up."}`)
			return
		}
		_, _ = io.WriteString(writer, `{"machine_id":4,"name":"vm","credential":"credential-`+string(rune('0'+fixture.enrollments))+`","endpoints":["https://customcode.example.com"]}`)
	}))
	t.Cleanup(server.Close)
	fixture.serverURL = server.URL
	fixture.plantBinary(t)
	return fixture
}

func (fixture *installFixture) plantBinary(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(outpostpath.Directory(fixture.home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outpostpath.Binary(fixture.home), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (fixture *installFixture) thisMachine() (outpostservice.Host, error) {
	return outpostservice.Host{
		OS:            fixture.operatingOS,
		HomeDirectory: fixture.home,
		Username:      "dev",
		UID:           501,
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			call := strings.Join(append([]string{name}, args...), " ")
			fixture.calls = append(fixture.calls, call)
			if fixture.failingCalls[call] {
				return "", errServiceCommandFailed
			}
			return fixture.outputs[call], nil
		},
		Sleep: func(time.Duration) {},
	}, nil
}

func (fixture *installFixture) install(args ...string) (exitCode int, stdout, stderr string) {
	var output, errors bytes.Buffer
	commands := []cli.Command{outpostcli.InstallCommand(fixture.thisMachine)}
	exitCode = cli.Run("outpost", commands, append([]string{"install"}, args...), &output, &errors)
	return exitCode, output.String(), errors.String()
}

func (fixture *installFixture) installWithToken() (exitCode int, stdout, stderr string) {
	return fixture.install("--token", "enroll-token", "--url", fixture.serverURL)
}

func (fixture *installFixture) configPath() string {
	return filepath.Join(fixture.home, ".customcode", "outpost", "config.json")
}

func assertConfig(t *testing.T, path, credential string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode %04o, want 0600", info.Mode().Perm())
	}
	config, err := outpost.LoadConfig(path)
	want := outpost.Config{Endpoints: []string{"https://customcode.example.com"}, Credential: credential}
	if err != nil || !reflect.DeepEqual(config, want) {
		t.Errorf("config %+v, error %v, want %+v", config, err, want)
	}
}

func TestInstallIsACommandOfTheOutpostWithASummary(t *testing.T) {
	for _, command := range outpostcli.Commands() {
		if command.Name == "install" && command.Summary != "" {
			return
		}
	}
	t.Fatal("the Outpost has no install command")
}

func TestInstallNeedsBothFlags(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	for _, args := range [][]string{{}, {"--token", "enroll-token"}, {"--url", fixture.serverURL}, {"--token", "enroll-token", "--url", fixture.serverURL, "extra"}} {
		exitCode, _, stderr := fixture.install(args...)
		if exitCode != 2 || !strings.Contains(stderr, "outpost install --token <token> --url <url>") {
			t.Errorf("args %v: exit code %d, stderr %q", args, exitCode, stderr)
		}
	}
	if fixture.enrollments != 0 {
		t.Errorf("%d enroll requests were sent", fixture.enrollments)
	}
}

func TestInstallOnLinuxEnrollsWritesThePrivateConfigAndStartsTheUnit(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	t.Setenv("CUSTOMCODE_OUTPOST_CONFIG", filepath.Join(t.TempDir(), "elsewhere.json"))

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 0 || stderr != "" {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
	assertConfig(t, fixture.configPath(), "credential-1")
	if _, err := os.Stat(outpostservice.SystemdUnitPath(fixture.home)); err != nil {
		t.Errorf("no unit: %v", err)
	}
	want := "Enrolled this Machine as \"vm\".\n" +
		"The Outpost runs as the systemd user service customcode-outpost.service.\n"
	if stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if last := fixture.calls[len(fixture.calls)-1]; last != "loginctl show-user dev --property=Linger" {
		t.Errorf("last call %q", last)
	}
}

func TestInstallAcceptsAURLWithATrailingSlash(t *testing.T) {
	fixture := newInstallFixture(t, "linux")

	exitCode, _, stderr := fixture.install("--token", "enroll-token", "--url", fixture.serverURL+"/")
	if exitCode != 0 {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
}

func TestInstallPrintsTheSudoLineWhenLingeringCannotBeTurnedOn(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	fixture.outputs = map[string]string{"loginctl show-user dev --property=Linger": "Linger=no\n"}
	fixture.failingCalls["loginctl enable-linger dev"] = true

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 0 {
		t.Fatalf("exit code %d, want 0: a lingering failure is not fatal", exitCode)
	}
	if !strings.Contains(stdout, "systemd user service") {
		t.Errorf("stdout %q", stdout)
	}
	want := "Warning: lingering is off for dev, so the Outpost stops when you log out and does not start at boot. Turn it on with:\n" +
		"  sudo loginctl enable-linger dev\n"
	if stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

func TestInstallWithoutASupervisorStillEnrollsAndPrintsTheForegroundCommand(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	fixture.failingCalls["systemctl --user show-environment"] = true

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 0 || stderr != "" {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
	assertConfig(t, fixture.configPath(), "credential-1")
	want := "Enrolled this Machine as \"vm\".\n" +
		"No systemd user session or launchd was found, so no service was installed and the Outpost is not running.\n" +
		"Start it in the foreground, or put this command under your own supervisor:\n" +
		"  ~/.customcode/outpost/outpost run\n"
	if stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if !reflect.DeepEqual(fixture.calls, []string{"systemctl --user show-environment"}) {
		t.Errorf("calls %v", fixture.calls)
	}
}

func TestInstallOnMacOSLoadsTheLaunchAgent(t *testing.T) {
	fixture := newInstallFixture(t, "darwin")
	fixture.failingCalls["launchctl print gui/501/com.customcode.outpost"] = true
	fixture.failingCalls["launchctl print user/501/com.customcode.outpost"] = true

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 0 || stderr != "" {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
	assertConfig(t, fixture.configPath(), "credential-1")
	want := "Enrolled this Machine as \"vm\".\n" +
		"The Outpost runs as the LaunchAgent com.customcode.outpost. Its log is ~/.customcode/outpost/outpost.log.\n"
	if stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
}

func TestInstallOnMacOSWarnsWhenTheAgentIsLoadedOutsideAGUISession(t *testing.T) {
	fixture := newInstallFixture(t, "darwin")
	fixture.failingCalls["launchctl print gui/501/com.customcode.outpost"] = true
	fixture.failingCalls["launchctl print user/501/com.customcode.outpost"] = true
	fixture.failingCalls["launchctl bootstrap gui/501 "+outpostservice.LaunchAgentPath(fixture.home)] = true

	exitCode, _, stderr := fixture.installWithToken()
	if exitCode != 0 {
		t.Fatalf("exit code %d", exitCode)
	}
	want := "Warning: this Machine has no GUI login session, so the Outpost was started outside one. " +
		"After a reboot it starts again only once you have logged in at the screen.\n"
	if stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

func TestInstallAgainReplacesTheCredentialAndRestartsTheService(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	if exitCode, _, stderr := fixture.installWithToken(); exitCode != 0 {
		t.Fatalf("first install: exit code %d, stderr %q", exitCode, stderr)
	}
	fixture.calls = nil

	exitCode, _, stderr := fixture.installWithToken()
	if exitCode != 0 || stderr != "" {
		t.Fatalf("second install: exit code %d, stderr %q", exitCode, stderr)
	}
	assertConfig(t, fixture.configPath(), "credential-2")
	wantCalls := []string{
		"systemctl --user show-environment",
		"systemctl --user daemon-reload",
		"systemctl --user enable customcode-outpost.service",
		"systemctl --user restart customcode-outpost.service",
		"loginctl show-user dev --property=Linger",
	}
	if !reflect.DeepEqual(fixture.calls, wantCalls) {
		t.Errorf("calls %v, want %v", fixture.calls, wantCalls)
	}
	entries, _ := os.ReadDir(outpostpath.Directory(fixture.home))
	if len(entries) != 2 {
		t.Errorf("the Outpost directory holds %d entries, want the binary and the config", len(entries))
	}
}

func TestInstallWithARefusedTokenWritesNothingAndInstallsNoService(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	fixture.enrollStatus = http.StatusForbidden

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 1 || stdout != "" || !strings.Contains(stderr, "This enroll token is used up.") {
		t.Fatalf("exit code %d, stdout %q, stderr %q", exitCode, stdout, stderr)
	}
	if _, err := os.Stat(fixture.configPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a config was written: %v", err)
	}
	if len(fixture.calls) != 0 {
		t.Errorf("calls %v", fixture.calls)
	}
}

func TestInstallSpendsNoTokenWhenTheBinaryIsNotInItsPlace(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	if err := os.Remove(outpostpath.Binary(fixture.home)); err != nil {
		t.Fatal(err)
	}

	exitCode, _, stderr := fixture.installWithToken()
	if exitCode != 1 || !strings.Contains(stderr, "~/.customcode/outpost/outpost") {
		t.Fatalf("exit code %d, stderr %q", exitCode, stderr)
	}
	if fixture.enrollments != 0 {
		t.Errorf("%d enroll requests were sent", fixture.enrollments)
	}
}

func TestInstallWhoseServiceCannotStartSaysTheMachineIsEnrolledAndHowToRunIt(t *testing.T) {
	fixture := newInstallFixture(t, "linux")
	fixture.failingCalls["systemctl --user restart customcode-outpost.service"] = true

	exitCode, stdout, stderr := fixture.installWithToken()
	if exitCode != 1 {
		t.Fatalf("exit code %d, want 1", exitCode)
	}
	if stdout != "Enrolled this Machine as \"vm\".\n" {
		t.Errorf("stdout %q", stdout)
	}
	if !strings.Contains(stderr, "systemctl --user restart customcode-outpost.service") || !strings.HasSuffix(stderr, "  ~/.customcode/outpost/outpost run\n") {
		t.Errorf("stderr %q", stderr)
	}
	assertConfig(t, fixture.configPath(), "credential-1")
}
