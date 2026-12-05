package outpostupgrade_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpostupgrade"
	"github.com/sspross/customcode-go/internal/upgradefreeze"
)

const (
	buildNamedByTheFrozenRecord       = "test"
	swapTimeOfTheFrozenRecord         = 1800000000
	frozenPreviousName                = "outpost.previous"
	frozenStateName                   = "upgrade.json"
	trialWindowMilliseconds           = 600
	noFallbackBeforeMilliseconds      = 200
	versionNamedByTheFrozenRecord     = "1.4.0"
	hashOfTheBuildNamedByFrozenRecord = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

func (host *machine) leaveTheFrozenHandoff() {
	host.t.Helper()
	directory := filepath.Dir(host.binaryPath)
	if err := os.WriteFile(filepath.Join(directory, frozenPreviousName), []byte(runningBuild), 0o700); err != nil {
		host.t.Fatal(err)
	}
	if err := os.WriteFile(host.binaryPath, []byte(buildNamedByTheFrozenRecord), 0o700); err != nil {
		host.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, frozenStateName), upgradefreeze.File(host.t, "pending_upgrade.json"), 0o600); err != nil {
		host.t.Fatal(err)
	}
}

func TestABuildSwappedInByAnOlderOutpostHonoursItsRecordAndGivesWayWhenTheServerNeverAnswers(t *testing.T) {
	stub := startServer(t)
	stub.refuseEveryHello()
	host := newMachine(t)
	host.leaveTheFrozenHandoff()

	host.startOutpost(stub.url, buildNamedByTheFrozenRecord, outpostupgrade.Options{
		ConnectWindow: trialWindowMilliseconds * time.Millisecond,
		Now:           func() time.Time { return time.Unix(swapTimeOfTheFrozenRecord, 0) },
	})

	select {
	case call := <-host.execs:
		upgradefreeze.Violated(t, "the build gave way at once (%#v): it did not count its window from swapped_at_unix_seconds of the record", call)
		return
	case <-time.After(noFallbackBeforeMilliseconds * time.Millisecond):
	}
	select {
	case call := <-host.execs:
		if call.binaryPath != host.binaryPath || len(call.arguments) != 2 || call.arguments[1] != "run" {
			upgradefreeze.Violated(t, "the process was replaced with %#v, want the same path and arguments", call)
		}
	case <-time.After(testWaitSeconds * time.Second):
		upgradefreeze.Violated(t, "a build that found the frozen pending record and a server that never answers did not give way to %s", frozenPreviousName)
		return
	}
	if content := host.read("outpost"); content != runningBuild {
		upgradefreeze.Violated(t, "the binary holds %q, want the build kept as %s", content, frozenPreviousName)
	}
	var failed struct {
		State   string `json:"state"`
		Version string `json:"version"`
		SHA256  string `json:"sha256"`
	}
	if err := json.Unmarshal([]byte(host.read(frozenStateName)), &failed); err != nil {
		t.Fatal(err)
	}
	if failed.State != "failed" || failed.Version != versionNamedByTheFrozenRecord || failed.SHA256 != hashOfTheBuildNamedByFrozenRecord {
		upgradefreeze.Violated(t, "the record the older build reads back is %+v, want the failed target of the frozen record", failed)
	}
}
