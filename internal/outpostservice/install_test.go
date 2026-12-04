package outpostservice_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpostservice"
)

var errCommandFailed = errors.New("exit status 1")

type recordedCommands struct {
	calls   []string
	outputs map[string]string
	failing map[string]int
	sleeps  int
}

func (recorded *recordedCommands) run(_ context.Context, name string, args ...string) (string, error) {
	call := strings.Join(append([]string{name}, args...), " ")
	recorded.calls = append(recorded.calls, call)
	if recorded.failing[call] != 0 {
		recorded.failing[call]--
		return "", errCommandFailed
	}
	return recorded.outputs[call], nil
}

func (recorded *recordedCommands) host(operatingSystem, homeDirectory string) outpostservice.Host {
	return outpostservice.Host{
		OS:            operatingSystem,
		HomeDirectory: homeDirectory,
		Username:      "dev",
		UID:           501,
		Run:           recorded.run,
		Sleep:         func(time.Duration) { recorded.sleeps++ },
	}
}

const (
	always                = 1 << 30
	lingerQuery           = "loginctl show-user dev --property=Linger"
	enableLinger          = "loginctl enable-linger dev"
	probeUserSession      = "systemctl --user show-environment"
	printGUIService       = "launchctl print gui/501/com.customcode.outpost"
	printUserService      = "launchctl print user/501/com.customcode.outpost"
	bootoutGUIService     = "launchctl bootout gui/501/com.customcode.outpost"
	bootoutUserService    = "launchctl bootout user/501/com.customcode.outpost"
	bootstrapIntoGUIPart  = "launchctl bootstrap gui/501 "
	bootstrapIntoUserPart = "launchctl bootstrap user/501 "
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func assertCalls(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestInstallOnLinuxWritesTheUnitAndEnablesAndRestartsIt(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=yes\n"}}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("linux", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Outcome{Supervisor: outpostservice.Systemd}); outcome != want {
		t.Errorf("outcome %+v, want %+v", outcome, want)
	}
	if got, want := readFile(t, outpostservice.SystemdUnitPath(home)), goldenFile(t, "customcode-outpost.service"); got != want {
		t.Errorf("unit on disk:\n%s", got)
	}
	assertCalls(t, recorded.calls, []string{
		probeUserSession,
		"systemctl --user daemon-reload",
		"systemctl --user enable customcode-outpost.service",
		"systemctl --user restart customcode-outpost.service",
		lingerQuery,
	})
}

func TestInstallOnLinuxReplacesAUnitLeftByAnEarlierInstall(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=yes\n"}}
	if _, err := outpostservice.Install(context.Background(), recorded.host("linux", home)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outpostservice.SystemdUnitPath(home), []byte("[Service]\nExecStart=/bin/false\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := outpostservice.Install(context.Background(), recorded.host("linux", home)); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, outpostservice.SystemdUnitPath(home)), goldenFile(t, "customcode-outpost.service"); got != want {
		t.Errorf("unit on disk:\n%s", got)
	}
}

func TestInstallOnLinuxTurnsLingeringOnWhenItIsOff(t *testing.T) {
	recorded := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=no\n"}}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("linux", t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if outcome.LingeringOff {
		t.Error("lingering is reported off although enable-linger succeeded")
	}
	if last := recorded.calls[len(recorded.calls)-1]; last != enableLinger {
		t.Errorf("last call %q, want %q", last, enableLinger)
	}
}

func TestInstallOnLinuxReportsLingeringOffWhenItCannotTurnItOn(t *testing.T) {
	recorded := &recordedCommands{
		outputs: map[string]string{lingerQuery: "Linger=no\n"},
		failing: map[string]int{enableLinger: always},
	}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("linux", t.TempDir()))
	if err != nil {
		t.Fatalf("a lingering failure must not fail the install: %v", err)
	}
	if want := (outpostservice.Outcome{Supervisor: outpostservice.Systemd, LingeringOff: true}); outcome != want {
		t.Errorf("outcome %+v, want %+v", outcome, want)
	}
	if got, want := outpostservice.EnableLingeringCommand("dev"), "sudo loginctl enable-linger dev"; got != want {
		t.Errorf("EnableLingeringCommand = %q, want %q", got, want)
	}
}

func TestInstallOnLinuxWithoutAUserSessionInstallsNothing(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{failing: map[string]int{probeUserSession: always}}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("linux", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Outcome{Supervisor: outpostservice.NoSupervisor}); outcome != want {
		t.Errorf("outcome %+v, want %+v", outcome, want)
	}
	if _, err := os.Stat(outpostservice.SystemdUnitPath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a unit was written without a supervisor to run it: %v", err)
	}
	assertCalls(t, recorded.calls, []string{probeUserSession})
}

func TestInstallOnLinuxFailsWhenTheUnitCannotBeStarted(t *testing.T) {
	recorded := &recordedCommands{failing: map[string]int{"systemctl --user restart customcode-outpost.service": always}}

	_, err := outpostservice.Install(context.Background(), recorded.host("linux", t.TempDir()))
	if !errors.Is(err, errCommandFailed) || !strings.Contains(err.Error(), "systemctl --user restart customcode-outpost.service") {
		t.Fatalf("got %v, want the failed command named", err)
	}
}

func TestInstallOnAnUnknownSystemInstallsNothing(t *testing.T) {
	recorded := &recordedCommands{}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("freebsd", t.TempDir()))
	if err != nil || outcome.Supervisor != outpostservice.NoSupervisor || len(recorded.calls) != 0 {
		t.Fatalf("outcome %+v, error %v, calls %v", outcome, err, recorded.calls)
	}
}

func TestInstallOnMacOSUnloadsAPriorAgentAndBootstrapsIntoTheGUIDomain(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{failing: map[string]int{printGUIService: always, printUserService: always}}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("darwin", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Outcome{Supervisor: outpostservice.Launchd}); outcome != want {
		t.Errorf("outcome %+v, want %+v", outcome, want)
	}
	plistPath := outpostservice.LaunchAgentPath(home)
	if got, want := readFile(t, plistPath), outpostservice.LaunchAgent(home); got != want {
		t.Errorf("plist on disk:\n%s", got)
	}
	assertCalls(t, recorded.calls, []string{
		bootoutGUIService,
		printGUIService,
		bootoutUserService,
		printUserService,
		bootstrapIntoGUIPart + plistPath,
	})
}

func TestInstallOnMacOSWaitsUntilThePriorAgentIsGone(t *testing.T) {
	recorded := &recordedCommands{failing: map[string]int{printUserService: always}}
	printsUntilGone := 3
	host := recorded.host("darwin", t.TempDir())
	host.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		output, err := recorded.run(ctx, name, args...)
		if strings.Join(append([]string{name}, args...), " ") == printGUIService {
			printsUntilGone--
			if printsUntilGone == 0 {
				return "", errCommandFailed
			}
		}
		return output, err
	}

	if _, err := outpostservice.Install(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if recorded.sleeps != 2 {
		t.Errorf("slept %d times, want 2", recorded.sleeps)
	}
}

func TestInstallOnMacOSFallsBackToTheUserDomainWithoutAGUISession(t *testing.T) {
	home := t.TempDir()
	plistPath := outpostservice.LaunchAgentPath(home)
	recorded := &recordedCommands{failing: map[string]int{
		printGUIService: always, printUserService: always,
		bootoutGUIService: always, bootoutUserService: always,
		bootstrapIntoGUIPart + plistPath: always,
	}}

	outcome, err := outpostservice.Install(context.Background(), recorded.host("darwin", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Outcome{Supervisor: outpostservice.Launchd, OutsideGUISession: true}); outcome != want {
		t.Errorf("outcome %+v, want %+v", outcome, want)
	}
	if last := recorded.calls[len(recorded.calls)-1]; last != bootstrapIntoUserPart+plistPath {
		t.Errorf("last call %q", last)
	}
}

func TestInstallOnMacOSFailsWhenNeitherDomainTakesTheAgent(t *testing.T) {
	home := t.TempDir()
	plistPath := outpostservice.LaunchAgentPath(home)
	recorded := &recordedCommands{failing: map[string]int{
		printGUIService: always, printUserService: always,
		bootstrapIntoGUIPart + plistPath:  always,
		bootstrapIntoUserPart + plistPath: always,
	}}

	_, err := outpostservice.Install(context.Background(), recorded.host("darwin", home))
	if !errors.Is(err, errCommandFailed) || !strings.Contains(err.Error(), bootstrapIntoUserPart) {
		t.Fatalf("got %v, want the failed bootstrap named", err)
	}
}

func isFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func TestInstallOnLinuxRecordsThatItSwitchedLingeringOn(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=no\n"}}

	if _, err := outpostservice.Install(context.Background(), recorded.host("linux", home)); err != nil {
		t.Fatal(err)
	}

	if !isFile(outpostservice.LingeringRecordPath(home)) {
		t.Fatal("no record that customcode switched lingering on")
	}
}

func TestInstallOnLinuxRecordsNothingWhenLingeringWasOnBeforeOrCouldNotBeSwitchedOn(t *testing.T) {
	for name, recorded := range map[string]*recordedCommands{
		"on before":                  {outputs: map[string]string{lingerQuery: "Linger=yes\n"}},
		"could not be switched on":   {outputs: map[string]string{lingerQuery: "Linger=no\n"}, failing: map[string]int{enableLinger: always}},
		"state could not be queried": {failing: map[string]int{lingerQuery: always, enableLinger: always}},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()

			if _, err := outpostservice.Install(context.Background(), recorded.host("linux", home)); err != nil {
				t.Fatal(err)
			}

			if isFile(outpostservice.LingeringRecordPath(home)) {
				t.Fatal("a record says customcode switched lingering on")
			}
		})
	}
}

func TestInstallAgainKeepsTheRecordOfTheInstallThatSwitchedLingeringOn(t *testing.T) {
	home := t.TempDir()
	first := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=no\n"}}
	if _, err := outpostservice.Install(context.Background(), first.host("linux", home)); err != nil {
		t.Fatal(err)
	}
	again := &recordedCommands{outputs: map[string]string{lingerQuery: "Linger=yes\n"}}

	if _, err := outpostservice.Install(context.Background(), again.host("linux", home)); err != nil {
		t.Fatal(err)
	}

	if !isFile(outpostservice.LingeringRecordPath(home)) {
		t.Fatal("the second install dropped the record of the first")
	}
}
