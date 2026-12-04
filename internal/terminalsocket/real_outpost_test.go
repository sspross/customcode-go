package terminalsocket_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpty"
)

func (s stack) runRealOutpost(machine fakeoutpost.Machine) {
	s.t.Helper()
	homeDirectory := s.t.TempDir()
	environ := []string{"SHELL=/bin/sh", "PATH=/usr/bin:/bin", "PS1=", "ENV=", "HOME=" + homeDirectory}
	shells := outpostpty.New(outpostpty.Options{Environ: func() []string { return environ }, HomeDirectory: homeDirectory})
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{s.endpoint}, Credential: machine.Credential},
		outpost.Options{Hostname: machine.Name, Terminals: shells.Terminals},
	)
	if err != nil {
		s.t.Fatal(err)
	}
	shells.Register(client)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = client.Run(ctx)
	}()
	s.t.Cleanup(func() {
		shells.Close()
		cancel()
		<-stopped
	})
	s.waitUntilConnected(machine)
}

func TestKeysTypedInTheBrowserRunInARealShellOnTheRealOutpost(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this system")
	}
	stack := newStack(t)
	projectDirectory := t.TempDir()
	if err := os.WriteFile(projectDirectory+"/notes.txt", []byte("held in the project directory\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	place := stack.workplaceIn("laptop", projectDirectory)
	stack.runRealOutpost(place.machine)
	viewer := stack.view(place.terminalID)

	viewer.typeInto("stty -echo; echo \"$TERM in $((40+2)) columns: $(stty size)\"; cat notes.txt\n")

	if printed := viewer.outputUntil("held in the project directory"); !strings.Contains(printed, "xterm-256color in 42 columns: 24 80") {
		t.Fatalf("the shell printed %q; want the composed TERM and the default 80x24 window", printed)
	}

	viewer.say(`{"type":"resize","cols":132,"rows":43}`)
	viewer.typeInto("echo \"resized to $(stty size)\"\n")
	viewer.outputUntil("resized to 43 132")

	late := stack.view(place.terminalID)
	if replayed := late.outputUntil("resized to 43 132"); !strings.Contains(replayed, "held in the project directory") {
		t.Fatalf("the late viewer's replay = %q; want everything the shell printed", replayed)
	}

	viewer.typeInto("exit 3\n")

	viewer.expectExitAfterOutput(`{"type":"exit","exitCode":3}`)
	late.expectExitAfterOutput(`{"type":"exit","exitCode":3}`)

	late.say(`{"type":"respawn"}`)
	late.expectControl(respawned)
	late.typeInto(fmt.Sprintf("echo \"a second shell at $(stty size) says $((%d+1))\"\n", 6))
	late.outputUntil("a second shell at 43 132 says 7")
}
