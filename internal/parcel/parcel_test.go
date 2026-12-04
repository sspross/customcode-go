package parcel_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/parcel"
)

const (
	badTokenDetail = "This request carries no live Terminal token — a Parcel must be mailed " +
		"from a Terminal customcode spawned, with its X-Customcode-Terminal header."
	goneDetail = "This parcel is no longer available."
)

func TestAFileMailedWithATerminalTokenWaitsInThePollOfItsProject(t *testing.T) {
	clock := moveTheClock(t)
	stack := newStack(t)
	website := stack.spawnedTerminal("website")

	parcel := stack.mailed(website, uploadedName, uploadedText)

	if parcel.Filename != servedName || parcel.SizeBytes != 18 || len(parcel.ParcelID) != 32 {
		t.Fatalf("accepted = %+v; want filename %q, 18 bytes and a 32 character id", parcel, servedName)
	}
	want := polledParcel{
		ID: parcel.ParcelID, Filename: servedName, SizeBytes: 18,
		ProjectID: website.projectID, TerminalID: website.terminalID, CreatedAt: clock.current,
	}
	polled := stack.polledParcels()
	if len(polled) != 1 || polled[parcel.ParcelID] != want {
		t.Fatalf("the poll holds %+v; want only %+v", polled, want)
	}
}

func TestAnUploadWithoutALiveTerminalTokenIsRefusedWithASentence(t *testing.T) {
	stack := newStack(t)
	deleted := stack.spawnedTerminal("website")
	if answer := stack.server.Send(http.MethodDelete, fmt.Sprintf("/api/terminals/%d", deleted.terminalID), "", stack.cookies...); answer.Status != http.StatusNoContent {
		t.Fatalf("delete the terminal: status = %d, body = %s", answer.Status, answer.Body)
	}
	retired := stack.spawnedTerminal("notes")
	stack.tokens.Unregister(retired.terminalID)

	for name, token := range map[string]string{
		"no token": "", "an unknown token": strings.Repeat("ab", 32),
		"the token of a deleted terminal": deleted.token, "a token no longer registered": retired.token,
	} {
		answer := stack.upload(token, uploadedName, []byte(uploadedText))
		if answer.Status != http.StatusForbidden || detailOf(t, answer) != badTokenDetail {
			t.Errorf("%s: status = %d, body = %s; want 403 with %q", name, answer.Status, answer.Body, badTokenDetail)
		}
	}
	if spooled := stack.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("refused uploads left %q in the spool", spooled)
	}
}

func TestASessionAloneDoesNotMailAParcel(t *testing.T) {
	stack := newStack(t)

	answer := stack.server.SendFile(uploadPath, fileField, uploadedName, []byte(uploadedText), stack.cookies...)

	if answer.Status != http.StatusForbidden || detailOf(t, answer) != badTokenDetail {
		t.Fatalf("status = %d, body = %s; want 403 with the token sentence", answer.Status, answer.Body)
	}
}

func TestAFileOverTheLimitIsRefusedWithASentenceNamingTheLimit(t *testing.T) {
	t.Cleanup(parcel.SetMaxFileBytes(1024))
	stack := newStack(t)
	website := stack.spawnedTerminal("website")

	atTheLimit := stack.upload(website.token, "exact.bin", make([]byte, 1024))
	overTheLimit := stack.upload(website.token, "Big Dump.bin", make([]byte, 1025))
	farOverTheLimit := stack.upload(website.token, "Big Dump.bin", make([]byte, 1024*1024))

	if atTheLimit.Status != http.StatusCreated {
		t.Fatalf("a file of exactly the limit: status = %d, body = %s; want 201", atTheLimit.Status, atTheLimit.Body)
	}
	wantDetail := "'Big Dump.bin' is larger than the 100 MB per-file parcel limit."
	for name, answer := range map[string]struct {
		Status int
		Body   string
	}{"one byte over": {overTheLimit.Status, overTheLimit.Body}, "far over": {farOverTheLimit.Status, farOverTheLimit.Body}} {
		if answer.Status != http.StatusRequestEntityTooLarge || !strings.Contains(answer.Body, wantDetail) {
			t.Errorf("%s: status = %d, body = %s; want 413 with %q", name, answer.Status, answer.Body, wantDetail)
		}
	}
	if spooled := stack.spooledFiles(); len(spooled) != 1 {
		t.Fatalf("the spool holds %q; want only the accepted file", spooled)
	}
}

func TestAnUploadWithoutAFileFieldIsRefused(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")

	answer := stack.server.SendFileWithHeaders(uploadPath, "attachment", uploadedName, []byte(uploadedText),
		tokenHeader(website.token))

	if answer.Status != http.StatusUnprocessableEntity || detailOf(t, answer) != "The upload carries no file." {
		t.Fatalf("status = %d, body = %s; want 422 naming the missing file", answer.Status, answer.Body)
	}
}

func TestAParcelDownloadsAsAnInertAttachmentAnyNumberOfTimes(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	parcel := stack.mailed(website, "Release Notes.MD", "# Notes\n")

	for attempt := range 2 {
		answer := stack.download(parcel.ParcelID)

		if answer.Status != http.StatusOK || answer.Body != "# Notes\n" {
			t.Fatalf("download %d: status = %d, body = %q; want the Markdown source", attempt, answer.Status, answer.Body)
		}
		for header, want := range map[string]string{
			"Content-Disposition":    `attachment; filename=release-notes.md`,
			"Content-Type":           "application/octet-stream",
			"Cache-Control":          "no-store",
			"X-Content-Type-Options": "nosniff",
			"Content-Length":         "8",
		} {
			if got := answer.Header.Get(header); got != want {
				t.Errorf("download %d: %s = %q; want %q", attempt, header, got, want)
			}
		}
	}
}

func TestADownloadNeedsASessionAndAKnownParcel(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	parcel := stack.mailed(website, uploadedName, uploadedText)

	if answer := stack.server.Get(downloadPath(parcel.ParcelID)); answer.Status != http.StatusUnauthorized {
		t.Fatalf("download without a session: status = %d; want 401", answer.Status)
	}
	answer := stack.download("0123456789abcdef0123456789abcdef")
	if answer.Status != http.StatusNotFound || detailOf(t, answer) != goneDetail {
		t.Fatalf("download of an unknown parcel: status = %d, body = %s; want 404 with %q", answer.Status, answer.Body, goneDetail)
	}
}

func TestADismissedParcelLeavesThePollAndTheSpool(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	dismissed := stack.mailed(website, uploadedName, uploadedText)
	kept := stack.mailed(website, "kept.txt", "kept")

	if answer := stack.dismiss(dismissed.ParcelID); answer.Status != http.StatusUnauthorized {
		t.Fatalf("dismiss without a session: status = %d; want 401", answer.Status)
	}
	for attempt := range 2 {
		if answer := stack.dismiss(dismissed.ParcelID, stack.cookies...); answer.Status != http.StatusNoContent || answer.Body != "" {
			t.Fatalf("dismiss %d: status = %d, body = %q; want an empty 204", attempt, answer.Status, answer.Body)
		}
	}

	polled := stack.polledParcels()
	if _, listed := polled[kept.ParcelID]; len(polled) != 1 || !listed {
		t.Fatalf("the poll holds %+v; want only the kept parcel", polled)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 1 {
		t.Fatalf("the spool holds %q; want one file", spooled)
	}
	if answer := stack.download(dismissed.ParcelID); answer.Status != http.StatusNotFound {
		t.Fatalf("download of the dismissed parcel: status = %d; want 404", answer.Status)
	}
}

func TestTheFiftyFirstParcelEvictsTheOldestWithItsSpoolFile(t *testing.T) {
	clock := moveTheClock(t)
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	notes := stack.spawnedTerminal("notes")
	oldest := stack.mailed(website, "oldest.txt", "oldest")
	for count := 2; count <= 50; count++ {
		clock.advanceSeconds(1)
		stack.mailed(notes, fmt.Sprintf("parcel-%d.txt", count), "x")
	}
	if polled := stack.polledParcels(); len(polled) != 50 {
		t.Fatalf("after 50 uploads the poll holds %d parcels; want 50", len(polled))
	}

	clock.advanceSeconds(1)
	newest := stack.mailed(notes, "newest.txt", "newest")

	polled := stack.polledParcels()
	_, oldestListed := polled[oldest.ParcelID]
	_, newestListed := polled[newest.ParcelID]
	if len(polled) != 50 || oldestListed || !newestListed {
		t.Fatalf("after the 51st upload: %d parcels, oldest listed = %t, newest listed = %t; want 50, false, true",
			len(polled), oldestListed, newestListed)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 50 {
		t.Fatalf("the spool holds %d files; want 50", len(spooled))
	}
	if answer := stack.download(oldest.ParcelID); answer.Status != http.StatusNotFound {
		t.Fatalf("download of the evicted parcel: status = %d; want 404", answer.Status)
	}
}

func TestAParcelLeavesThePollAndTheSpoolAfterFourHours(t *testing.T) {
	clock := moveTheClock(t)
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	parcel := stack.mailed(website, uploadedName, uploadedText)

	clock.advanceSeconds(4 * 60 * 60)
	if _, listed := stack.polledParcels()[parcel.ParcelID]; !listed {
		t.Fatal("the parcel left the poll at 14400 s; want it kept that long")
	}
	clock.advanceSeconds(1)

	if answer := stack.download(parcel.ParcelID); answer.Status != http.StatusNotFound {
		t.Fatalf("download after 14401 s: status = %d; want 404", answer.Status)
	}
	if polled := stack.polledParcels(); len(polled) != 0 {
		t.Fatalf("after 14401 s the poll holds %+v; want nothing", polled)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("after 14401 s the spool holds %q; want nothing", spooled)
	}
}

func TestARestartLeavesNoParcelAndNoSpoolFile(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	parcel := stack.mailed(website, uploadedName, uploadedText)
	if spooled := stack.spooledFiles(); len(spooled) != 1 {
		t.Fatalf("before the restart the spool holds %q; want one file", spooled)
	}

	restarted := stack.restarted()

	if spooled := restarted.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("after the restart the spool holds %q; want nothing", spooled)
	}
	if polled := restarted.polledParcels(); len(polled) != 0 {
		t.Fatalf("after the restart the poll holds %+v; want nothing", polled)
	}
	if answer := restarted.download(parcel.ParcelID); answer.Status != http.StatusNotFound {
		t.Fatalf("download after the restart: status = %d; want 404", answer.Status)
	}
}

func TestTheSpoolIsReadableByTheServerAccountOnly(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	stack.mailed(website, uploadedName, uploadedText)

	if mode := stack.spoolFileMode(); mode != 0o600 {
		t.Fatalf("the spooled file has mode %o; want 600", mode)
	}
}

func TestAMarkdownParcelHasNoRenderedPrintedOrPreviewedForm(t *testing.T) {
	stack := newStack(t)
	website := stack.spawnedTerminal("website")
	parcel := stack.mailed(website, "Release Notes.MD", "# Notes\n")

	for _, form := range []string{"pdf", "print", "preview", "view", "render"} {
		path := "/api/parcels/" + parcel.ParcelID + "/" + form
		if answer := stack.server.Get(path, stack.cookies...); answer.Status != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, body = %q; want 404, a Markdown Parcel is its source and nothing else", path, answer.Status, answer.Body)
		}
	}
	if answer := stack.download(parcel.ParcelID); answer.Body != "# Notes\n" {
		t.Errorf("the Parcel downloads as %q after the refused forms; want its source", answer.Body)
	}
}
