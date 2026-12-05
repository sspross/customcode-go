package configsync_test

import (
	"net/http"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestAConnectingMachineGetsExactlyOneSyncPerHarness(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")

	outpost := stack.connect(laptop, nil)

	for key, sync := range stack.syncsForEveryHarness(outpost) {
		if want := wire.ConfigTarPath(sync.SyncID); sync.URL != want || sync.SyncID == "" {
			t.Errorf("sync of %s = %+v; want the url %s", key, sync, want)
		}
	}
	stack.assertNothingWasSentTo(laptop, outpost)
}

func TestTheTarOfASyncCarriesThatHarnessResolvedPayload(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	stack.write("shared", "skills/review/SKILL.md", "review\n")
	stack.write("pi", "AGENTS.md", "for pi\n")

	syncs := stack.syncsForEveryHarness(stack.connect(laptop, nil))

	pi := stack.fetchedMembers(syncs["pi"], laptop)
	claude := stack.fetchedMembers(syncs["claude"], laptop)
	if pi["AGENTS.md"] != "for pi\n" || pi["skills/review/SKILL.md"] != "review\n" {
		t.Fatalf("tar of pi = %v; want its own file and the shared skill", pi)
	}
	if _, carried := claude["AGENTS.md"]; carried || claude["skills/review/SKILL.md"] != "review\n" {
		t.Fatalf("tar of claude = %v; want the shared skill only", claude)
	}
	if len(pi["hash"]) != 64 || pi["hash"] == claude["hash"] {
		t.Fatalf("hash members = %q and %q; want two different content hashes", pi["hash"], claude["hash"])
	}
	answer := stack.fetch(syncs["pi"].URL, laptop.Credential)
	if answer.Header.Get("Content-Type") != "application/gzip" || answer.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers = %v; want gzip that is never stored", answer.Header)
	}
}

func TestAMachineReportingTheServersHashesInHelloGetsNoSync(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	first := stack.connect(laptop, nil)
	applied := stack.appliedStates(stack.syncsForEveryHarness(first), laptop)
	first.Disconnect()
	stack.WaitUntil("the Machine is gone", func() bool { _, isConnected := stack.hub.Connection(laptop.ID); return !isConnected })

	outpost := stack.connect(laptop, applied)

	stack.assertNothingWasSentTo(laptop, outpost)
}

func TestAWriteSyncsOnlyTheHarnessesWhoseHashItMoves(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	outpost := stack.connect(laptop, nil)
	stack.reportApplied(laptop, outpost, stack.appliedStates(stack.syncsForEveryHarness(outpost), laptop))

	stack.write("pi", "AGENTS.md", "for pi\n")

	if sync := stack.nextSyncs(outpost, 1)[0]; sync.Harness != "pi" {
		t.Fatalf("sync after a write to pi's section names %q", sync.Harness)
	}
	stack.assertNothingWasSentTo(laptop, outpost)
}

func TestAnOutdatedOutpostGetsNoSyncAtAll(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")

	outpost := stack.connectReporting(laptop, olderRelease, nil)
	stack.write("shared", "skills/review/SKILL.md", "review\n")

	stack.assertNothingWasSentTo(laptop, outpost)
}

func TestASecondWriteSupersedesThePendingTar(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	outpost := stack.connect(laptop, nil)
	stack.reportApplied(laptop, outpost, stack.appliedStates(stack.syncsForEveryHarness(outpost), laptop))
	stack.write("codex", "AGENTS.md", "first\n")
	first := stack.nextSyncs(outpost, 1)[0]
	if got := stack.fetchedMembers(first, laptop)["AGENTS.md"]; got != "first\n" {
		t.Fatalf("first tar carries %q", got)
	}

	stack.write("codex", "AGENTS.md", "second\n")

	second := stack.nextSyncs(outpost, 1)[0]
	if answer := stack.fetch(first.URL, laptop.Credential); answer.Status != http.StatusNotFound {
		t.Fatalf("superseded tar answered %d; want 404", answer.Status)
	}
	if got := stack.fetchedMembers(second, laptop)["AGENTS.md"]; got != "second\n" {
		t.Fatalf("second tar carries %q", got)
	}
}

func TestTheTarIsServedOnlyToItsMachine(t *testing.T) {
	stack := newStack(t)
	laptop, vm := stack.Enroll("laptop"), stack.Enroll("vm")
	sync := stack.syncsForEveryHarness(stack.connect(laptop, nil))["claude"]

	answers := map[string]int{
		"no credential":            stack.fetch(sync.URL, "").Status,
		"an unknown credential":    stack.fetch(sync.URL, "not-a-credential").Status,
		"another Machine":          stack.fetch(sync.URL, vm.Credential).Status,
		"an unknown sync":          stack.fetch(wire.ConfigTarPath("5f0c"), laptop.Credential).Status,
		"a path that is not a tar": stack.fetch("/outpost/config/"+sync.SyncID, laptop.Credential).Status,
		"its Machine":              stack.fetch(sync.URL, laptop.Credential).Status,
	}

	want := map[string]int{
		"no credential": 401, "an unknown credential": 401, "another Machine": 404,
		"an unknown sync": 404, "a path that is not a tar": 404, "its Machine": 200,
	}
	for who, status := range answers {
		if status != want[who] {
			t.Errorf("fetch with %s answered %d; want %d", who, status, want[who])
		}
	}
}

func TestAStoreWriteNudgesEveryConnectedMachine(t *testing.T) {
	stack := newStack(t)
	laptop, vm := stack.Enroll("laptop"), stack.Enroll("vm")
	onLaptop, onVM := stack.connect(laptop, nil), stack.connect(vm, nil)
	stack.reportApplied(laptop, onLaptop, stack.appliedStates(stack.syncsForEveryHarness(onLaptop), laptop))
	stack.reportApplied(vm, onVM, stack.appliedStates(stack.syncsForEveryHarness(onVM), vm))

	stack.write("opencode", "AGENTS.md", "for opencode\n")

	forLaptop, forVM := stack.nextSyncs(onLaptop, 1)[0], stack.nextSyncs(onVM, 1)[0]
	if forLaptop.Harness != "opencode" || forVM.Harness != "opencode" || forLaptop.SyncID == forVM.SyncID {
		t.Fatalf("syncs = %+v and %+v; want one of opencode each, under its own id", forLaptop, forVM)
	}
	if answer := stack.fetch(forVM.URL, laptop.Credential); answer.Status != http.StatusNotFound {
		t.Fatalf("the vm's tar answered the laptop with %d; want 404", answer.Status)
	}
}

func TestASyncResultSettlesItsTarAndAForeignOneDoesNot(t *testing.T) {
	stack := newStack(t)
	laptop, vm := stack.Enroll("laptop"), stack.Enroll("vm")
	onLaptop, onVM := stack.connect(laptop, nil), stack.connect(vm, nil)
	sync := stack.syncsForEveryHarness(onLaptop)["claude"]
	settledOnVM := stack.syncsForEveryHarness(onVM)["claude"]

	onVM.Send(wire.SyncResult{SyncID: sync.SyncID, Harness: "claude", OK: true})
	onVM.Send(wire.SyncResult{SyncID: settledOnVM.SyncID, Harness: "claude", OK: true})
	stack.WaitUntil("the vm's own result is settled", func() bool {
		return stack.fetch(settledOnVM.URL, vm.Credential).Status == http.StatusNotFound
	})
	if answer := stack.fetch(sync.URL, laptop.Credential); answer.Status != http.StatusOK {
		t.Fatalf("a result from another Machine settled the tar: %d", answer.Status)
	}

	onLaptop.Send(wire.SyncResult{SyncID: sync.SyncID, Harness: "claude", OK: false, Error: "disk full"})

	stack.WaitUntil("the laptop's result is settled", func() bool {
		return stack.fetch(sync.URL, laptop.Credential).Status == http.StatusNotFound
	})
}

func TestADisconnectedMachinesTarsAreGone(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	outpost := stack.connect(laptop, nil)
	sync := stack.syncsForEveryHarness(outpost)["claude"]

	outpost.Disconnect()

	stack.WaitUntil("the tar is gone", func() bool {
		return stack.fetch(sync.URL, laptop.Credential).Status == http.StatusNotFound
	})
}
