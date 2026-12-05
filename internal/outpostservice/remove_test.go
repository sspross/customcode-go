package outpostservice_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostservice"
)

const (
	disableUnit  = "systemctl --user disable customcode-outpost.service"
	reloadUnits  = "systemctl --user daemon-reload"
	stopUnit     = "systemctl --user stop customcode-outpost.service"
	plantedUnit  = "[Service]\n"
	plantedAgent = "<plist/>\n"
)

func plantFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there (error %v)", path, err)
	}
}

func TestRemoveOnLinuxDisablesTheUnitAndDeletesItsFileWithoutStoppingIt(t *testing.T) {
	home := t.TempDir()
	plantFile(t, outpostservice.SystemdUnitPath(home), plantedUnit)
	recorded := &recordedCommands{}

	removal, err := outpostservice.Remove(context.Background(), recorded.host("linux", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Removal{Supervisor: outpostservice.Systemd, HadServiceFile: true}); removal != want {
		t.Errorf("removal %+v, want %+v", removal, want)
	}
	assertGone(t, outpostservice.SystemdUnitPath(home))
	assertCalls(t, recorded.calls, []string{probeUserSession, disableUnit, reloadUnits})
}

func TestStopOnLinuxStopsTheUnit(t *testing.T) {
	recorded := &recordedCommands{}

	outpostservice.Stop(context.Background(), recorded.host("linux", t.TempDir()), outpostservice.Systemd)

	assertCalls(t, recorded.calls, []string{stopUnit})
}

func TestRemoveOnLinuxWithoutAnInstalledUnitFailsNothing(t *testing.T) {
	home := t.TempDir()
	recorded := &recordedCommands{failing: map[string]int{disableUnit: always, stopUnit: always}}
	host := recorded.host("linux", home)

	removal, err := outpostservice.Remove(context.Background(), host)
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Removal{Supervisor: outpostservice.Systemd}); removal != want {
		t.Errorf("removal %+v, want %+v", removal, want)
	}
	outpostservice.Stop(context.Background(), host, removal.Supervisor)
	assertCalls(t, recorded.calls, []string{probeUserSession, disableUnit, reloadUnits, stopUnit})
}

func TestRemoveWithoutASupervisorStillDeletesALeftoverUnitFileAndRunsNoServiceCommand(t *testing.T) {
	home := t.TempDir()
	plantFile(t, outpostservice.SystemdUnitPath(home), plantedUnit)
	recorded := &recordedCommands{failing: map[string]int{probeUserSession: always}}
	host := recorded.host("linux", home)

	removal, err := outpostservice.Remove(context.Background(), host)
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Removal{Supervisor: outpostservice.NoSupervisor, HadServiceFile: true}); removal != want {
		t.Errorf("removal %+v, want %+v", removal, want)
	}
	outpostservice.Stop(context.Background(), host, removal.Supervisor)
	assertGone(t, outpostservice.SystemdUnitPath(home))
	assertCalls(t, recorded.calls, []string{probeUserSession})
}

func TestRemoveOnMacOSDeletesThePlistAndLeavesTheAgentLoaded(t *testing.T) {
	home := t.TempDir()
	plantFile(t, outpostservice.LaunchAgentPath(home), plantedAgent)
	recorded := &recordedCommands{}

	removal, err := outpostservice.Remove(context.Background(), recorded.host("darwin", home))
	if err != nil {
		t.Fatal(err)
	}
	if want := (outpostservice.Removal{Supervisor: outpostservice.Launchd, HadServiceFile: true}); removal != want {
		t.Errorf("removal %+v, want %+v", removal, want)
	}
	assertGone(t, outpostservice.LaunchAgentPath(home))
	assertCalls(t, recorded.calls, nil)
}

func TestStopOnMacOSBootsTheAgentOutOfBothDomains(t *testing.T) {
	recorded := &recordedCommands{failing: map[string]int{printGUIService: always, printUserService: always}}

	outpostservice.Stop(context.Background(), recorded.host("darwin", t.TempDir()), outpostservice.Launchd)

	assertCalls(t, recorded.calls, []string{bootoutGUIService, printGUIService, bootoutUserService, printUserService})
}

func TestRemoveReportsAServiceFileItCannotDelete(t *testing.T) {
	home := t.TempDir()
	plantFile(t, filepath.Join(outpostservice.SystemdUnitPath(home), "in-the-way"), plantedUnit)
	recorded := &recordedCommands{}

	if _, err := outpostservice.Remove(context.Background(), recorded.host("linux", home)); err == nil {
		t.Fatal("no error for a unit path that cannot be deleted")
	}
}

func TestRemoveOnLinuxSaysWhetherTheInstallSwitchedLingeringOn(t *testing.T) {
	home := t.TempDir()
	plantFile(t, outpostservice.SystemdUnitPath(home), plantedUnit)
	plantFile(t, outpostservice.LingeringRecordPath(home), "")

	removal, err := outpostservice.Remove(context.Background(), (&recordedCommands{}).host("linux", home))
	if err != nil {
		t.Fatal(err)
	}

	if want := (outpostservice.Removal{Supervisor: outpostservice.Systemd, HadServiceFile: true, SwitchedLingeringOn: true}); removal != want {
		t.Errorf("removal %+v, want %+v", removal, want)
	}
}

func TestSwitchLingeringOffRunsTheCommandAndReportsItsFailure(t *testing.T) {
	recorded := &recordedCommands{}
	if err := outpostservice.SwitchLingeringOff(context.Background(), recorded.host("linux", t.TempDir())); err != nil {
		t.Fatal(err)
	}
	assertCalls(t, recorded.calls, []string{"loginctl disable-linger dev"})

	refused := &recordedCommands{failing: map[string]int{"loginctl disable-linger dev": always}}
	if err := outpostservice.SwitchLingeringOff(context.Background(), refused.host("linux", t.TempDir())); err == nil {
		t.Fatal("a refused disable-linger was reported as done")
	}
	if got, want := outpostservice.DisableLingeringCommand("dev"), "sudo loginctl disable-linger dev"; got != want {
		t.Errorf("DisableLingeringCommand = %q, want %q", got, want)
	}
}
