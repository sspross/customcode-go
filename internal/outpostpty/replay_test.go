package outpostpty_test

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

const waitForGo = "while [ ! -e go ]; do sleep 0.02; done; "

func TestOutputWhileDisconnectedIsReplayedInOrderAfterAttachThenLiveOutputContinues(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory, ScrollbackBytes: 1000})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+"echo first-$((40+2)); echo second-$((40+3))\n")
	server.assertStillServing()

	server.disconnect()
	touch(t, filepath.Join(directory, "go"))
	server.waitUntilBuffered(7, "first-42\r\nsecond-43\r\n")
	server.reconnect()

	if got, want := server.replay(7), "first-42\r\nsecond-43\r\n"; got != want {
		t.Fatalf("replayed %q, want %q", got, want)
	}
	server.typeInto(7, "echo live-$((1+1))\n")
	if got, want := server.outputUntil(7, "live-2\r\n"), "live-2\r\n"; got != want {
		t.Fatalf("after the replay got %q, want %q", got, want)
	}
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("after the live output the Outpost sent %#v", arrived)
	}
}

func TestTheBufferKeepsOnlyTheNewestBytesWithinTheSpawnsScrollbackBound(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory, ScrollbackBytes: 10})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+"echo 0123456789; echo abcdefghij\n")
	server.assertStillServing()

	server.disconnect()
	touch(t, filepath.Join(directory, "go"))
	server.waitUntilBuffered(7, "cdefghij\r\n")
	server.reconnect()

	if got, want := server.replay(7), "cdefghij\r\n"; got != want {
		t.Fatalf("replayed %q, want %q", got, want)
	}
}

func TestAReplayedBufferIsNotReplayedAgainByTheNextAttach(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+"echo buffered-$((40+2))\n")
	server.assertStillServing()
	server.disconnect()
	touch(t, filepath.Join(directory, "go"))
	server.waitUntilBuffered(7, "buffered-42\r\n")
	server.reconnect()
	if got, want := server.replay(7), "buffered-42\r\n"; got != want {
		t.Fatalf("replayed %q, want %q", got, want)
	}

	if got := server.replay(7); got != "" {
		t.Fatalf("the second attach replayed %q", got)
	}
}

func TestAfterAReconnectOutputIsHeldBackUntilTheAttach(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.silenceEcho(7)
	server.disconnect()
	hello := server.reconnect()
	if want := (wire.HelloTerminals{{TerminalID: 7, Alive: true}}); !reflect.DeepEqual(hello.Terminals, want) {
		t.Fatalf("hello announced %#v, want %#v", hello.Terminals, want)
	}

	server.typeInto(7, "echo held-$((40+2))\n")
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("before the attach the Outpost sent %#v", arrived)
	}

	server.waitUntilBuffered(7, "held-42\r\n")
	if got, want := server.replay(7), "held-42\r\n"; got != want {
		t.Fatalf("replayed %q, want %q", got, want)
	}
}

func TestAnExitWhileDisconnectedIsAnnouncedWithItsCodeInTheNextHelloOnly(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.spawn(wire.Spawn{TerminalID: 8, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+"exit 3\n")
	server.assertStillServing()

	server.disconnect()
	touch(t, filepath.Join(directory, "go"))
	waitUntilTerminalExited(t, server, 7)
	hello := server.reconnect()

	exitCode := 3
	want := wire.HelloTerminals{{TerminalID: 7, Alive: false, ExitCode: &exitCode}, {TerminalID: 8, Alive: true}}
	if !reflect.DeepEqual(hello.Terminals, want) {
		t.Fatalf("hello announced %#v, want %#v", hello.Terminals, want)
	}
	server.send(wire.Attach{TerminalID: 7})
	server.assertStillServing()
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("after the hello announced the exit the Outpost sent %#v", arrived)
	}
	server.disconnect()
	hello = server.reconnect()
	if want := (wire.HelloTerminals{{TerminalID: 8, Alive: true}}); !reflect.DeepEqual(hello.Terminals, want) {
		t.Fatalf("the second hello announced %#v, want %#v", hello.Terminals, want)
	}
}

func waitUntilTerminalExited(t *testing.T, server *stubServer, terminalID uint32) {
	t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		for _, announced := range server.manager.Terminals() {
			if announced.TerminalID == terminalID && !announced.Alive {
				return
			}
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	t.Fatalf("terminal %d did not exit", terminalID)
}

func TestAnExitBetweenTheHelloAndTheAttachIsReportedBehindTheReplay(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+"echo last-$((40+2))-words; exec sh -c 'exit 4'\n")
	server.assertStillServing()
	server.disconnect()
	hello := server.reconnect()
	if want := (wire.HelloTerminals{{TerminalID: 7, Alive: true}}); !reflect.DeepEqual(hello.Terminals, want) {
		t.Fatalf("hello announced %#v, want %#v", hello.Terminals, want)
	}
	touch(t, filepath.Join(directory, "go"))
	waitUntilTerminalExited(t, server, 7)
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("before the attach the Outpost sent %#v", arrived)
	}

	if got, want := server.replay(7), "last-42-words\r\n"; got != want {
		t.Fatalf("replayed %q, want %q", got, want)
	}
	exit, isExit := server.nextMessage("the exit").(wire.Exit)
	if !isExit || exit.TerminalID != 7 || exit.ExitCode == nil || *exit.ExitCode != 4 {
		t.Fatalf("got %#v, want terminal 7 with exit code 4", exit)
	}
	waitUntilNoTerminalIsLeft(t, server)
}

func waitUntilNoTerminalIsLeft(t *testing.T, server *stubServer) {
	t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if len(server.manager.Terminals()) == 0 {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	t.Fatalf("terminals after the exit: %#v", server.manager.Terminals())
}

func TestAttachForAnUnknownTerminalIsIgnored(t *testing.T) {
	server := startOutpost(t, machine{})

	server.send(wire.Attach{TerminalID: 99})

	server.assertStillServing()
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("after the attach the Outpost sent %#v", arrived)
	}
}
