package machinestate_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/machinestate"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	appliedHash = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	serverHash  = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

func applied() wire.ConfigState { return wire.ConfigState{Hash: new(appliedHash)} }

func failedWith(text string) wire.ConfigState { return wire.ConfigState{Error: new(text)} }

func TestOnlyTheHarnessesOfThisReleaseAreParsed(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{
		"claude":        applied(),
		"pi":            failedWith("disk full"),
		"a-later-agent": applied(),
	})

	want := machinestate.States{
		"claude": {Hash: new(appliedHash)},
		"pi":     {Error: new("disk full")},
	}
	if !reflect.DeepEqual(states, want) {
		t.Fatalf("Parse = %+v; want %+v", states, want)
	}
}

func TestAFrameWithNoConfigAtAllParsesEmpty(t *testing.T) {
	if states := machinestate.Parse(nil); len(states) != 0 {
		t.Fatalf("Parse(nil) = %+v; want no state", states)
	}
}

func TestTheVerdictNamesEachReportedState(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{
		"claude":   applied(),
		"pi":       failedWith("disk full"),
		"opencode": {},
		"codex":    {Hash: new(""), Error: nil},
	})

	want := map[string]machinestate.Verdict{
		"claude":      machinestate.Current,
		"pi":          machinestate.Failed,
		"opencode":    machinestate.Pending,
		"codex":       machinestate.Pending,
		"antigravity": machinestate.Unknown,
	}
	for _, each := range harness.All() {
		if got := states.Verdict(each); got != want[each.Key] {
			t.Errorf("verdict of %s = %q; want %q", each.Key, got, want[each.Key])
		}
	}
}

func TestAnErrorBesideASurvivingHashIsAFailedApply(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": {Hash: new(appliedHash), Error: new("could not write settings.json")}})

	if got := states.Verdict(harness.ClaudeCode); got != machinestate.Failed {
		t.Fatalf("verdict = %q; want failed", got)
	}
	if states.HasApplied(harness.ClaudeCode) {
		t.Fatal("a Harness with an apply error reads applied")
	}
}

func TestAnEmptyApplyErrorIsStillAFailedApply(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": {Hash: new(appliedHash), Error: new("")}})

	if got := states.Verdict(harness.ClaudeCode); got != machinestate.Failed {
		t.Fatalf("verdict = %q; want failed", got)
	}
}

func TestTheAppliedHarnessesAreTheCurrentOnesInHarnessOrder(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{
		"codex":    applied(),
		"claude":   applied(),
		"pi":       failedWith("disk full"),
		"opencode": {},
	})

	var keys []string
	for _, each := range states.Applied() {
		keys = append(keys, each.Key)
	}
	if want := []string{"claude", "codex"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("applied = %v; want %v", keys, want)
	}
}

func TestAMatchingHashNeedsNoSync(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": {Hash: new(serverHash)}})

	if states.NeedsSync(harness.ClaudeCode, serverHash) {
		t.Fatal("a Harness reporting the server's hash needs a sync")
	}
}

func TestAStaleHashANullHashAndAnAbsentHarnessNeedASync(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": applied(), "pi": {}})

	for _, each := range []harness.Harness{harness.ClaudeCode, harness.Pi, harness.Codex} {
		if !states.NeedsSync(each, serverHash) {
			t.Errorf("%s needs no sync; want one", each.Key)
		}
	}
}

func TestAFailedApplyThatKeptTheServersHashNeedsNoSync(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": {Hash: new(serverHash), Error: new("disk full")}})

	if states.NeedsSync(harness.ClaudeCode, serverHash) {
		t.Fatal("a sync is decided by the hash alone")
	}
}

func TestAppliedConfigDirsAndNoErrorsAreFit(t *testing.T) {
	fitness := machinestate.Parse(wire.ConfigStates{"claude": applied(), "pi": applied()}).Fitness()

	if !fitness.Fit() || fitness.Verdict != machinestate.Fit || fitness.Refusal() != "" {
		t.Fatalf("fitness = %+v, refusal %q; want fit with no refusal", fitness, fitness.Refusal())
	}
}

func TestAReportNamingNoHarnessAtAllBlocksNothing(t *testing.T) {
	if fitness := machinestate.Parse(nil).Fitness(); !fitness.Fit() {
		t.Fatalf("fitness = %+v; want fit", fitness)
	}
}

func TestAStaleHashLeavesTheMachineFit(t *testing.T) {
	states := machinestate.Parse(wire.ConfigStates{"claude": applied()})

	if !states.NeedsSync(harness.ClaudeCode, serverHash) || !states.Fitness().Fit() {
		t.Fatal("fitness followed hash equality with the server")
	}
}

func TestAnApplyErrorIsUnfitWithTheRealErrorPerHarness(t *testing.T) {
	fitness := machinestate.Parse(wire.ConfigStates{
		"claude":      failedWith("disk full"),
		"pi":          applied(),
		"opencode":    {},
		"antigravity": failedWith("~/.gemini/config is not a directory"),
	}).Fitness()

	if fitness.Fit() || fitness.Verdict != machinestate.Unfit {
		t.Fatalf("fitness = %+v; want unfit", fitness)
	}
	want := "This Machine's Config Dir did not land. Claude Code: disk full Antigravity: ~/.gemini/config is not a directory"
	if got := fitness.Refusal(); got != want {
		t.Fatalf("refusal = %q; want %q", got, want)
	}
}

func TestAHarnessAttestingNothingAppliedIsNotYetFit(t *testing.T) {
	fitness := machinestate.Parse(wire.ConfigStates{"claude": applied(), "pi": {}}).Fitness()

	if fitness.Fit() || fitness.Verdict != machinestate.NotYet {
		t.Fatalf("fitness = %+v; want not yet", fitness)
	}
	want := "This Machine has not reported an applied Config Dir yet. The reconcile runs when its Outpost connects; " +
		"if its Outpost row reads outdated, press Upgrade."
	if got := fitness.Refusal(); got != want {
		t.Fatalf("refusal = %q; want %q", got, want)
	}
}
