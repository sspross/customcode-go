package outpostdrop_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostdrop"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	dropID     = "0f3c9a1b2d4e5f60718293a4b5c6d7e8"
	remoteName = "20260102-030405-a1b2c3-shot.png"
)

type servedDrops struct {
	status    int
	body      string
	asked     []string
	failsWith error
}

func (served *servedDrops) fetch(_ context.Context, path string) (*http.Response, error) {
	served.asked = append(served.asked, path)
	if served.failsWith != nil {
		return nil, served.failsWith
	}
	return &http.Response{
		StatusCode: served.status,
		Status:     http.StatusText(served.status),
		Body:       io.NopCloser(strings.NewReader(served.body)),
	}, nil
}

func dropInto(directory string) wire.Drop {
	return wire.Drop{DropID: dropID, TerminalID: 7, URL: "/outpost/drops/" + dropID, Dir: directory, Name: remoteName}
}

func TestADropIsFetchedOnceAndWrittenUnderItsNameIntoTheDirectory(t *testing.T) {
	homeDirectory := t.TempDir()
	served := &servedDrops{status: http.StatusOK, body: "IMGBYTES"}
	receiver := outpostdrop.New(outpostdrop.Options{Fetch: served.fetch, HomeDirectory: homeDirectory})

	result := receiver.Receive(context.Background(), dropInto("~/drops/today"))

	wantPath := filepath.Join(homeDirectory, "drops", "today", remoteName)
	if want := (wire.DropResult{DropID: dropID, TerminalID: 7, OK: true, Path: wantPath}); result != want {
		t.Fatalf("result = %+v; want %+v", result, want)
	}
	written, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != "IMGBYTES" {
		t.Fatalf("the file holds %q; want %q", written, "IMGBYTES")
	}
	if len(served.asked) != 1 || served.asked[0] != "/outpost/drops/"+dropID {
		t.Fatalf("fetched %q; want the drop's URL once", served.asked)
	}
	entries, err := os.ReadDir(filepath.Dir(wantPath))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("the directory holds %d entries; want only the dropped file", len(entries))
	}
}

func TestADroppedFileIsReadableByItsOwnerOnly(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "drops")
	served := &servedDrops{status: http.StatusOK, body: "IMGBYTES"}
	receiver := outpostdrop.New(outpostdrop.Options{Fetch: served.fetch})

	result := receiver.Receive(context.Background(), dropInto(directory))

	for path, wantPermissions := range map[string]os.FileMode{directory: 0o700, result.Path: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != wantPermissions {
			t.Errorf("%s has permissions %o; want %o", path, info.Mode().Perm(), wantPermissions)
		}
	}
}

func TestARefusedFetchFailsTheDropAndLeavesNoFile(t *testing.T) {
	directory := t.TempDir()
	served := &servedDrops{status: http.StatusNotFound, body: "gone"}
	receiver := outpostdrop.New(outpostdrop.Options{Fetch: served.fetch})

	result := receiver.Receive(context.Background(), dropInto(directory))

	if result.OK || result.Path != "" || !strings.Contains(result.Error, "Not Found") {
		t.Fatalf("result = %+v; want a failure naming the server's answer", result)
	}
	if result.DropID != dropID || result.TerminalID != 7 {
		t.Fatalf("result = %+v; want the drop's ids", result)
	}
	if entries, _ := os.ReadDir(directory); len(entries) != 0 {
		t.Fatalf("the directory holds %d entries; want none", len(entries))
	}
}

func TestAFetchThatCannotReachTheServerFailsTheDrop(t *testing.T) {
	served := &servedDrops{failsWith: errors.New("connection refused")}
	receiver := outpostdrop.New(outpostdrop.Options{Fetch: served.fetch})

	result := receiver.Receive(context.Background(), dropInto(t.TempDir()))

	if result.OK || !strings.Contains(result.Error, "connection refused") {
		t.Fatalf("result = %+v; want a failure carrying the fetch error", result)
	}
}

func TestADropThatWouldLeaveItsDirectoryOrTheServerIsRefusedBeforeAnyFetch(t *testing.T) {
	directory := t.TempDir()
	valid := dropInto(directory)
	refused := map[string]func(drop *wire.Drop){
		"a name with a directory":   func(drop *wire.Drop) { drop.Name = "../outside.png" },
		"a nested name":             func(drop *wire.Drop) { drop.Name = "inner/shot.png" },
		"the parent directory":      func(drop *wire.Drop) { drop.Name = ".." },
		"an empty name":             func(drop *wire.Drop) { drop.Name = "" },
		"a relative directory":      func(drop *wire.Drop) { drop.Dir = "drops" },
		"an empty directory":        func(drop *wire.Drop) { drop.Dir = "" },
		"a URL of another host":     func(drop *wire.Drop) { drop.URL = "https://other.example/outpost/drops/" + dropID },
		"a URL with a host in it":   func(drop *wire.Drop) { drop.URL = "//other.example/outpost/drops/" + dropID },
		"a URL starting a userinfo": func(drop *wire.Drop) { drop.URL = "@other.example/outpost/drops/" + dropID },
	}
	for name, change := range refused {
		t.Run(name, func(t *testing.T) {
			served := &servedDrops{status: http.StatusOK, body: "IMGBYTES"}
			receiver := outpostdrop.New(outpostdrop.Options{Fetch: served.fetch})
			drop := valid
			change(&drop)

			result := receiver.Receive(context.Background(), drop)

			if result.OK || result.Error == "" {
				t.Fatalf("result = %+v; want a failure", result)
			}
			if len(served.asked) != 0 {
				t.Fatalf("fetched %q; want no fetch", served.asked)
			}
			if entries, _ := os.ReadDir(directory); len(entries) != 0 {
				t.Fatalf("the directory holds %d entries; want none", len(entries))
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(directory), "outside.png")); err == nil {
				t.Fatal("a file was written outside the drop directory")
			}
		})
	}
}
