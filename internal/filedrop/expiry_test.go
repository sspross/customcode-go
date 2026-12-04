package filedrop_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/filedrop"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/wire"
)

type movedClock struct {
	current time.Time
}

func moveTheClock(t *testing.T) *movedClock {
	t.Helper()
	clock := &movedClock{current: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)}
	t.Cleanup(filedrop.SetNow(func() time.Time { return clock.current }))
	return clock
}

func (clock *movedClock) advanceSeconds(seconds int) {
	clock.current = clock.current.Add(time.Duration(seconds) * time.Second)
}

func TestAPendingDropLeavesTheLedgerAndTheSpoolAfterAnHour(t *testing.T) {
	clock := moveTheClock(t)
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	stack.connect(laptop)
	dropID := stack.drop(terminalID)

	clock.advanceSeconds(3600)
	if _, listed := stack.polledDrops()[dropID]; !listed {
		t.Fatal("the pending drop left the poll at 3600 s; want it kept that long")
	}
	clock.advanceSeconds(1)

	if polled := stack.polledDrops(); len(polled) != 0 {
		t.Fatalf("after 3601 s the poll holds %+v; want nothing", polled)
	}
	if spooled := stack.spooledFiles(); len(spooled) != 0 {
		t.Fatalf("after 3601 s the spool holds %q; want nothing", spooled)
	}
	if response := stack.fetch(dropID, laptop.Credential); response.StatusCode != http.StatusNotFound {
		t.Fatalf("fetch of the expired drop: status = %d; want 404", response.StatusCode)
	}
}

func TestASettledDropLeavesTheLedgerAfterFiveMinutes(t *testing.T) {
	clock := moveTheClock(t)
	stack := newStack(t)
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	outpost := stack.connect(laptop)
	dropID := stack.drop(terminalID)
	clock.advanceSeconds(3000)
	outpost.Send(wire.DropResult{DropID: dropID, TerminalID: uint32(terminalID), OK: true, Path: "/tmp/shot.png"})
	if polled := stack.waitUntilDrop(dropID, "landed"); polled.UpdatedAt != "2026-01-02T03:54:05Z" {
		t.Fatalf("updated_at = %q; want the time of the result", polled.UpdatedAt)
	}

	clock.advanceSeconds(300)
	if _, listed := stack.polledDrops()[dropID]; !listed {
		t.Fatal("the settled drop left the poll at 300 s; want it kept that long")
	}
	clock.advanceSeconds(1)

	if polled := stack.polledDrops(); len(polled) != 0 {
		t.Fatalf("after 301 s the poll holds %+v; want nothing", polled)
	}
}

func TestAStartingServerClearsTheSpoolOfThePreviousRun(t *testing.T) {
	dataDirectory := t.TempDir()
	orphan := filepath.Join(dataDirectory, spoolFolder, "drop-123456")
	if err := os.MkdirAll(filepath.Dir(orphan), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphan, []byte("left by the run before"), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := store.Open(context.Background(), dataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })

	if _, err := httpserver.NewHandler(httpserver.Dependencies{
		Store: opened, URL: "https://customcode.example.com", DataDirectory: dataDirectory,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("the orphaned spool file is still there (stat error: %v)", err)
	}
}
