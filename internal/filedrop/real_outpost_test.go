package filedrop_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostdrop"
)

func (s stack) runRealOutpost(machine fakeoutpost.Machine, homeDirectory string) {
	s.T.Helper()
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{s.Endpoint}, Credential: machine.Credential},
		outpost.Options{Hostname: machine.Name},
	)
	if err != nil {
		s.T.Fatal(err)
	}
	outpostdrop.New(outpostdrop.Options{HomeDirectory: homeDirectory}).Register(client)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	s.T.Cleanup(func() {
		cancel()
		<-stopped
	})
	s.WaitUntilConnected(machine)
}

func TestTheRealOutpostFetchesADropWritesItAndItsPathIsTyped(t *testing.T) {
	stack := newStackDroppingInto(t, "~/dropped")
	laptop := stack.Enroll("laptop")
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
	if status := stack.fetchStatus(dropID, laptop.Credential); status != http.StatusNotFound {
		t.Fatalf("a second fetch of the drop: status = %d; want 404", status)
	}
}
