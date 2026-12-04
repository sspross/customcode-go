package osupdates_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/osupdates"
	"github.com/sspross/customcode-go/internal/wire"
)

const aptGetPath = "/usr/bin/apt-get"

type fakeMachine struct {
	hasAptGet        bool
	simulationFile   string
	simulationFails  bool
	rebootRequired   bool
	rebootPackages   string
	startedPrograms  []string
	rebootMarkerPath string
}

func (machine *fakeMachine) seam(t *testing.T) osupdates.Machine {
	t.Helper()
	if machine.rebootMarkerPath == "" {
		machine.rebootMarkerPath = filepath.Join(t.TempDir(), "reboot-required")
	}
	if machine.rebootRequired {
		writeFile(t, machine.rebootMarkerPath, "*** System restart required ***\n")
	}
	if machine.rebootPackages != "" {
		writeFile(t, machine.rebootMarkerPath+".pkgs", machine.rebootPackages)
	}
	return osupdates.Machine{
		LookPath: func(program string) (string, error) {
			if program == "apt-get" && machine.hasAptGet {
				return aptGetPath, nil
			}
			return "", errors.New("not found")
		},
		Run: func(_ context.Context, program string, arguments ...string) ([]byte, error) {
			machine.startedPrograms = append(machine.startedPrograms, program+" "+strings.Join(arguments, " "))
			if machine.simulationFails {
				return []byte("E: Could not open the package lists\n"), errors.New("exit status 100")
			}
			output, err := os.ReadFile(filepath.Join("testdata", machine.simulationFile))
			if err != nil {
				t.Fatal(err)
			}
			return output, nil
		},
		RebootRequiredPath: machine.rebootMarkerPath,
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAMachineWithoutAptGetHasNoReportAndStartsNoProgram(t *testing.T) {
	machine := &fakeMachine{hasAptGet: false, rebootRequired: true}

	_, hasReport := osupdates.Probe(context.Background(), machine.seam(t))

	if hasReport {
		t.Fatal("a Machine without apt-get has a report; want none")
	}
	if len(machine.startedPrograms) != 0 {
		t.Fatalf("started %v; want no program", machine.startedPrograms)
	}
}

func TestPendingUpdatesAreThePackagesASimulatedUpgradeWouldInstall(t *testing.T) {
	for simulationFile, wantCount := range map[string]int{
		"ubuntu-upgrade-simulation.txt":     3,
		"debian-upgrade-simulation.txt":     2,
		"nothing-to-upgrade-simulation.txt": 0,
	} {
		machine := &fakeMachine{hasAptGet: true, simulationFile: simulationFile}

		report, hasReport := osupdates.Probe(context.Background(), machine.seam(t))

		want := wire.OSUpdates{PendingCount: wantCount, RebootRequiredPackages: []string{}}
		if !hasReport || !reflect.DeepEqual(report, want) {
			t.Errorf("%s: report = %+v, has report = %v; want %+v", simulationFile, report, hasReport, want)
		}
		wantStarted := []string{aptGetPath + " -s -o Debug::NoLocking=true upgrade"}
		if !reflect.DeepEqual(machine.startedPrograms, wantStarted) {
			t.Errorf("%s: started %v; want %v", simulationFile, machine.startedPrograms, wantStarted)
		}
	}
}

func TestARebootIsNeededWhenTheMarkerFileExistsAndNamesItsPackagesOnce(t *testing.T) {
	machine := &fakeMachine{
		hasAptGet: true, simulationFile: "nothing-to-upgrade-simulation.txt",
		rebootRequired: true, rebootPackages: "linux-image-6.8.0-45\nlibc6\n\nlinux-image-6.8.0-45\n",
	}

	report, hasReport := osupdates.Probe(context.Background(), machine.seam(t))

	want := wire.OSUpdates{RebootRequired: true, RebootRequiredPackages: []string{"linux-image-6.8.0-45", "libc6"}}
	if !hasReport || !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %+v, has report = %v; want %+v", report, hasReport, want)
	}
}

func TestAFailingSimulationCountsNothingAndStillReportsTheReboot(t *testing.T) {
	machine := &fakeMachine{hasAptGet: true, simulationFails: true, rebootRequired: true}

	report, hasReport := osupdates.Probe(context.Background(), machine.seam(t))

	want := wire.OSUpdates{RebootRequired: true, RebootRequiredPackages: []string{}}
	if !hasReport || !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %+v, has report = %v; want %+v", report, hasReport, want)
	}
}
