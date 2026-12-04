package filedrop_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/wire"
)

var stampedScreenShot = regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{6}-screen-shot\.png$`)

func TestADroppedFileIsAnnouncedToTheMachineOfItsTerminal(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	outpost := stack.connect(laptop)

	dropID := stack.drop(terminalID)

	announced := nextDrop(t, outpost)
	if !stampedScreenShot.MatchString(announced.Name) {
		t.Fatalf("remote name = %q; want a stamped, sanitized screen-shot.png", announced.Name)
	}
	want := wire.Drop{
		DropID: dropID, TerminalID: uint32(terminalID), URL: "/outpost/drops/" + dropID,
		Dir: "/tmp/customcode-drops", Name: announced.Name,
	}
	if announced != want {
		t.Fatalf("announced %+v; want %+v", announced, want)
	}
	if len(dropID) != 32 {
		t.Fatalf("drop id %q; want 32 hex digits", dropID)
	}
	polled := stack.waitUntilDrop(dropID, "pending")
	if polled.TerminalID != terminalID || polled.Path != "" || polled.Error != "" {
		t.Fatalf("polled %+v; want a pending drop of terminal %d", polled, terminalID)
	}
}

func TestTheDropDirectoryIsTheConfiguredOne(t *testing.T) {
	stack := newStackDroppingInto(t, "~/dropped")
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	outpost := stack.connect(laptop)

	stack.drop(terminalID)

	if announced := nextDrop(t, outpost); announced.Dir != "~/dropped" {
		t.Fatalf("directory = %q; want the configured one", announced.Dir)
	}
}

func TestTheMachineFetchesItsDropOnceWithItsCredential(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	server := stack.enroll("server")
	terminalID := stack.terminalOn(laptop)
	stack.connect(laptop)
	dropID := stack.drop(terminalID)
	if spooled := stack.spooledFiles(); len(spooled) != 1 {
		t.Fatalf("the data directory spools %q; want the one upload", spooled)
	}

	if response := stack.fetch(dropID, ""); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("fetch without a credential: status = %d; want 401", response.StatusCode)
	}
	if response := stack.fetch(dropID, "not-a-credential"); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("fetch with an unknown credential: status = %d; want 401", response.StatusCode)
	}
	if response := stack.fetch(dropID, server.Credential); response.StatusCode != http.StatusNotFound {
		t.Fatalf("fetch by another Machine: status = %d; want 404", response.StatusCode)
	}
	if response := stack.fetch("0f3c9a1b2d4e5f60718293a4b5c6d7e8", laptop.Credential); response.StatusCode != http.StatusNotFound {
		t.Fatalf("fetch of an unknown drop: status = %d; want 404", response.StatusCode)
	}

	first := stack.fetch(dropID, laptop.Credential)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first fetch: status = %d; want 200", first.StatusCode)
	}
	if content := bodyOf(t, first); content != uploadedContent {
		t.Fatalf("first fetch: body = %q; want %q", content, uploadedContent)
	}
	for header, want := range map[string]string{
		"Content-Type": "application/octet-stream", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
	} {
		if got := first.Header.Get(header); got != want {
			t.Errorf("first fetch: %s = %q; want %q", header, got, want)
		}
	}
	if second := stack.fetch(dropID, laptop.Credential); second.StatusCode != http.StatusNotFound {
		t.Fatalf("second fetch: status = %d; want 404", second.StatusCode)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("after the fetch the data directory still spools %q", spooled)
	}
}

func TestALandedDropTypesItsPathAndASpaceIntoTheTerminal(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	outpost := stack.connect(laptop)
	dropID := stack.drop(terminalID)
	announced := nextDrop(t, outpost)
	landedAt := "/tmp/customcode-drops/" + announced.Name

	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: landedAt})

	polled := stack.waitUntilDrop(dropID, "landed")
	if polled.Path != landedAt || polled.Error != "" {
		t.Fatalf("polled %+v; want the landed path", polled)
	}
	if typed := shell.textOnceTyped(t); typed != landedAt+" " {
		t.Fatalf("typed %q; want the path and one space, no Enter", typed)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("a settled drop still spools %q", spooled)
	}
}

func TestAFailedDropShowsItsErrorAndTypesNothing(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	outpost := stack.connect(laptop)
	dropID := stack.drop(terminalID)

	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), Error: "no space left on device"})

	polled := stack.waitUntilDrop(dropID, "failed")
	if polled.Error != "no space left on device" || polled.Path != "" {
		t.Fatalf("polled %+v; want the Machine's error", polled)
	}
	if typed := shell.text(); typed != "" {
		t.Fatalf("typed %q; want nothing", typed)
	}
}

func TestALandedPathThatWouldPressAKeyIsNotTyped(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	outpost := stack.connect(laptop)
	dropID := stack.drop(terminalID)

	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: "/tmp/shot.png\nreboot\n"})

	if polled := stack.waitUntilDrop(dropID, "failed"); polled.Error == "" || polled.Path != "" {
		t.Fatalf("polled %+v; want a failure with a reason", polled)
	}
	if typed := shell.text(); typed != "" {
		t.Fatalf("typed %q; want nothing", typed)
	}
}

func TestAResultFromAnotherMachineIsIgnored(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	server := stack.enroll("server")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	stack.connect(laptop)
	otherOutpost := stack.connect(server)
	dropID := stack.drop(terminalID)

	otherOutpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: "/tmp/planted.png"})
	stack.waitUntilItsPongWasHandled(server, otherOutpost)

	if polled := stack.polledDrops()[dropID]; polled.State != "pending" || polled.Path != "" {
		t.Fatalf("polled %+v; want the drop still pending", polled)
	}
	if typed := shell.text(); typed != "" {
		t.Fatalf("typed %q; want nothing", typed)
	}
	if response := stack.fetch(dropID, laptop.Credential); response.StatusCode != http.StatusOK {
		t.Fatalf("the Machine of the drop fetches it afterwards: status = %d; want 200", response.StatusCode)
	}
}

func TestASecondResultForASettledDropChangesNothing(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	outpost := stack.connect(laptop)
	dropID := stack.drop(terminalID)
	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: "/tmp/first.png"})
	stack.waitUntilDrop(dropID, "landed")

	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: "/tmp/second.png"})
	stack.waitUntilItsPongWasHandled(laptop, outpost)

	if polled := stack.polledDrops()[dropID]; polled.Path != "/tmp/first.png" {
		t.Fatalf("polled %+v; want the first result kept", polled)
	}
	if typed := shell.textOnceTyped(t); typed != "/tmp/first.png " {
		t.Fatalf("typed %q; want the first path once", typed)
	}
}

func assertRefused(t *testing.T, answer apitest.Answer, wantStatus int, wantDetail string) {
	t.Helper()
	var refusal struct {
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal([]byte(answer.Body), &refusal)
	if answer.Status != wantStatus || refusal.Detail != wantDetail {
		t.Fatalf("status = %d, body = %s; want %d %q", answer.Status, answer.Body, wantStatus, wantDetail)
	}
}

func TestADropOntoADisconnectedMachineIsRefused(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)

	answer := stack.upload(terminalID, uploadedName, []byte(uploadedContent))

	assertRefused(t, answer, http.StatusConflict,
		"Machine 'laptop' is not connected — its Outpost must be dialed in before files can be dropped there.")
	if len(stack.polledDrops()) != 0 || len(stack.spooledFiles()) != 0 {
		t.Fatalf("a refused drop left %+v in the poll and %q in the spool", stack.polledDrops(), stack.spooledFiles())
	}
}

func TestADropOntoAProjectWithoutAMachineIsRefused(t *testing.T) {
	stack := newStack(t)
	terminalID := stack.terminalOn(stack.enroll("laptop"))
	unlinked := stack.server.Send(http.MethodPatch, "/api/projects/1", `{"machine_id":null}`, stack.cookies...)
	if unlinked.Status != http.StatusOK {
		t.Fatalf("unlink the Machine: status = %d, body = %s", unlinked.Status, unlinked.Body)
	}

	answer := stack.upload(terminalID, uploadedName, []byte(uploadedContent))

	assertRefused(t, answer, http.StatusConflict, "This Project has no Machine — link a Machine first, then open it.")
}

func TestADropOntoAnUnknownTerminalIsNotFound(t *testing.T) {
	stack := newStack(t)

	for _, target := range []string{"/api/terminals/999/drop", "/api/terminals/first/drop"} {
		answer := stack.server.SendFile(target, "file", uploadedName, []byte(uploadedContent), stack.cookies...)
		assertRefused(t, answer, http.StatusNotFound, "Not Found")
	}
}

func TestADropWithoutASessionIsRefused(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	outpost := stack.connect(laptop)

	answer := stack.server.SendFile(dropPath(terminalID), "file", uploadedName, []byte(uploadedContent))

	if answer.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401", answer.Status)
	}
	stack.waitUntilItsPongWasHandled(laptop, outpost)
	if len(stack.polledDrops()) != 0 {
		t.Fatalf("the poll holds %+v; want no drop", stack.polledDrops())
	}
}

func TestAFileOverTheLimitIsRefusedAndNothingIsKept(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	stack.connect(laptop)
	const megabyte = 1024 * 1024

	oneByteOver := stack.upload(terminalID, "big dump.bin", bytes.Repeat([]byte{'x'}, 25*megabyte+1))

	assertRefused(t, oneByteOver, http.StatusRequestEntityTooLarge, "'big dump.bin' is larger than the 25 MB per-file drop limit.")
	if len(stack.polledDrops()) != 0 || len(stack.spooledFiles()) != 0 {
		t.Fatalf("a refused drop left %+v in the poll and %q in the spool", stack.polledDrops(), stack.spooledFiles())
	}

	atTheLimit := stack.upload(terminalID, "big dump.bin", bytes.Repeat([]byte{'x'}, 25*megabyte))
	if atTheLimit.Status != http.StatusAccepted {
		t.Fatalf("a file of exactly 25 MB: status = %d, body = %s; want 202", atTheLimit.Status, atTheLimit.Body)
	}
}

func TestAnUploadWithoutTheFileFieldIsRefused(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	stack.connect(laptop)

	answer := stack.server.SendFile(dropPath(terminalID), "attachment", uploadedName, []byte(uploadedContent), stack.cookies...)

	if answer.Status != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s; want 422", answer.Status, answer.Body)
	}
	if len(stack.spooledFiles()) != 0 {
		t.Fatalf("the spool holds %q; want nothing", stack.spooledFiles())
	}
}

func TestThePollGivesTheTimeOfTheLastChange(t *testing.T) {
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	stack.connect(laptop)
	before := time.Now().Add(-time.Second)

	dropID := stack.drop(terminalID)

	updatedAt, err := time.Parse(time.RFC3339Nano, stack.polledDrops()[dropID].UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	if updatedAt.Before(before) || updatedAt.After(time.Now().Add(time.Second)) {
		t.Fatalf("updated_at = %s; want about now", updatedAt)
	}
}
