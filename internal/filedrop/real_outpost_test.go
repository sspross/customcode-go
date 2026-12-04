package filedrop_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostdrop"
)

func (s stack) runRealOutpost(machine fakeoutpost.Machine, homeDirectory string) {
	s.t.Helper()
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{s.endpoint}, Credential: machine.Credential},
		outpost.Options{Hostname: machine.Name},
	)
	if err != nil {
		s.t.Fatal(err)
	}
	outpostdrop.New(outpostdrop.Options{HomeDirectory: homeDirectory}).Register(client)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	s.t.Cleanup(func() {
		cancel()
		<-stopped
	})
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		var machines []struct {
			ID        int  `json:"id"`
			Connected bool `json:"connected"`
		}
		if err := json.Unmarshal([]byte(s.server.Get("/api/machines", s.cookies...).Body), &machines); err != nil {
			s.t.Fatal(err)
		}
		for _, listed := range machines {
			if listed.ID == machine.ID && listed.Connected {
				return
			}
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("timed out waiting until machine %d is connected", machine.ID)
}

func TestTheRealOutpostFetchesADropWritesItAndItsPathIsTyped(t *testing.T) {
	stack := newStackDroppingInto(t, "~/dropped")
	laptop := stack.enroll("laptop")
	terminalID := stack.terminalOn(laptop)
	shell := stack.liveShellOf(terminalID)
	homeDirectory := t.TempDir()
	stack.runRealOutpost(laptop, homeDirectory)

	dropID := stack.drop(terminalID)

	landed := stack.waitUntilDrop(dropID, "landed")
	if filepath.Dir(landed.Path) != filepath.Join(homeDirectory, "dropped") || !stampedScreenShot.MatchString(filepath.Base(landed.Path)) {
		t.Fatalf("landed at %q; want a stamped screen-shot.png in the drop directory under the home directory", landed.Path)
	}
	written, err := os.ReadFile(landed.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != uploadedContent {
		t.Fatalf("the file on the Machine holds %q; want %q", written, uploadedContent)
	}
	if typed := shell.textOnceTyped(t); typed != landed.Path+" " {
		t.Fatalf("typed %q; want the path and one space, no Enter", typed)
	}
	if again := stack.fetch(dropID, laptop.Credential); again.StatusCode != http.StatusNotFound {
		t.Fatalf("a second fetch of the drop: status = %d; want 404", again.StatusCode)
	}
}
