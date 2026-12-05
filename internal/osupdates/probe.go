package osupdates

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	aptGet                    = "apt-get"
	installLinePrefix         = "Inst "
	rebootRequiredPath        = "/var/run/reboot-required"
	rebootPackagesSuffix      = ".pkgs"
	simulationTimeoutSeconds  = 120
	simulationWaitDelaySecond = 5
)

var simulatedUpgrade = []string{"-s", "-o", "Debug::NoLocking=true", "upgrade"}

type Machine struct {
	LookPath           func(program string) (string, error)
	Run                func(ctx context.Context, program string, arguments ...string) ([]byte, error)
	RebootRequiredPath string
}

func ThisMachine() Machine {
	return Machine{LookPath: exec.LookPath, Run: runInTheCLocale, RebootRequiredPath: rebootRequiredPath}
}

func runInTheCLocale(ctx context.Context, program string, arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, simulationTimeoutSeconds*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, program, arguments...)
	command.Env = append(os.Environ(), "LC_ALL=C")
	command.WaitDelay = simulationWaitDelaySecond * time.Second
	return command.Output()
}

func Probe(ctx context.Context, machine Machine) (report wire.OSUpdates, hasReport bool) {
	program, err := machine.LookPath(aptGet)
	if err != nil {
		return wire.OSUpdates{}, false
	}
	report.RebootRequiredPackages = []string{}
	if output, err := machine.Run(ctx, program, simulatedUpgrade...); err == nil {
		report.PendingCount = installLines(output)
	}
	if _, err := os.Stat(machine.RebootRequiredPath); err == nil {
		report.RebootRequired = true
		report.RebootRequiredPackages = packagesNamedIn(machine.RebootRequiredPath + rebootPackagesSuffix)
	}
	return report, true
}

func installLines(simulation []byte) (count int) {
	lines := bufio.NewScanner(bytes.NewReader(simulation))
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), installLinePrefix) {
			count++
		}
	}
	return count
}

func packagesNamedIn(path string) []string {
	packages := []string{}
	content, err := os.ReadFile(path)
	if err != nil {
		return packages
	}
	for line := range strings.SplitSeq(string(content), "\n") {
		name := strings.TrimSpace(line)
		if name != "" && !slices.Contains(packages, name) {
			packages = append(packages, name)
		}
	}
	return packages
}
