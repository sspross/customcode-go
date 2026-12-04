package terminal_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/terminal"
)

const (
	waitSeconds        = 5
	longerThanAWindow  = 30 * time.Millisecond
	scrollbackBytes    = 1_000_000
	terminalID         = 7
	exitedWithNoCode   = `{"type":"exit","exitCode":null}`
	projectDirectory   = "~/website"
	printedChunkBytes  = 400_000
	replayedChunkBytes = 64 * 1024
)

type remoteShell struct {
	spawns chan terminal.SpawnRequest
}

func (shell remoteShell) Spawn(request terminal.SpawnRequest) { shell.spawns <- request }
func (remoteShell) Write([]byte)                              {}
func (remoteShell) Resize(int, int)                           {}
func (remoteShell) PauseReading()                             {}
func (remoteShell) ResumeReading()                            {}
func (remoteShell) Kill()                                     {}

type screen struct {
	t      *testing.T
	frames chan terminal.Frame
}

func startedRuntime(t *testing.T) *terminal.Runtime {
	t.Helper()
	runtime := terminal.NewRegistry().GetOrCreate(terminalID)
	shell := remoteShell{spawns: make(chan terminal.SpawnRequest, 1)}
	opener := runtime.Attach(func(terminal.Frame) error { return nil })
	defer runtime.Detach(opener)
	if !runtime.Start(shell, projectDirectory, map[string]string{"TERM": "xterm-256color"}) {
		t.Fatal("a fresh runtime refused to start")
	}
	want := terminal.SpawnRequest{Dir: projectDirectory, Cols: 80, Rows: 24, ScrollbackBytes: scrollbackBytes}
	got := <-shell.spawns
	if got.Env["TERM"] != "xterm-256color" || len(got.Env) != 1 {
		t.Fatalf("spawn env = %v; want only TERM", got.Env)
	}
	got.Env = nil
	if got.Dir != want.Dir || got.Cols != want.Cols || got.Rows != want.Rows || got.ScrollbackBytes != want.ScrollbackBytes {
		t.Fatalf("spawn request = %+v; want %+v", got, want)
	}
	runtime.FinishSpawn(true, "")
	return runtime
}

func attached(t *testing.T, runtime *terminal.Runtime) screen {
	t.Helper()
	viewing := screen{t: t, frames: make(chan terminal.Frame, 256)}
	viewer := runtime.Attach(func(frame terminal.Frame) error {
		viewing.frames <- frame
		return nil
	})
	t.Cleanup(func() { runtime.Detach(viewer) })
	return viewing
}

func (viewing screen) expect(wantControl bool, want string) {
	viewing.t.Helper()
	select {
	case frame := <-viewing.frames:
		if frame.IsControl != wantControl || string(frame.Data) != want {
			viewing.t.Fatalf("frame = %q (control: %v); want %q (control: %v)", frame.Data, frame.IsControl, want, wantControl)
		}
	case <-time.After(waitSeconds * time.Second):
		viewing.t.Fatalf("timed out waiting for the frame %q", want)
	}
}

func TestOutputInsideTheCoalesceWindowLeavesAsOneFrameAndTheFirstChunkAtOnce(t *testing.T) {
	runtime := startedRuntime(t)
	viewing := attached(t, runtime)

	runtime.FeedOutput([]byte("first"))
	runtime.FeedOutput([]byte("second,"))
	runtime.FeedOutput([]byte("third"))

	viewing.expect(false, "first")
	viewing.expect(false, "second,third")

	time.Sleep(longerThanAWindow)
	runtime.FeedOutput([]byte("after a pause"))

	viewing.expect(false, "after a pause")
}

func TestCoalescedOutputLeavesBeforeTheExitThatFollowsIt(t *testing.T) {
	runtime := startedRuntime(t)
	viewing := attached(t, runtime)

	runtime.FeedOutput([]byte("first"))
	runtime.FeedOutput([]byte("last words"))
	runtime.FeedExit(nil)

	viewing.expect(false, "first")
	viewing.expect(false, "last words")
	viewing.expect(true, exitedWithNoCode)
}

func TestTheScrollbackKeepsOnlyTheNewestBytes(t *testing.T) {
	runtime := startedRuntime(t)
	var printed []byte
	for _, fill := range []byte("abc") {
		chunk := bytes.Repeat([]byte{fill}, printedChunkBytes)
		printed = append(printed, chunk...)
		runtime.FeedOutput(chunk)
	}

	viewing := attached(t, runtime)

	var replayed []byte
	for len(replayed) < scrollbackBytes {
		select {
		case frame := <-viewing.frames:
			if frame.IsControl || len(frame.Data) > replayedChunkBytes {
				t.Fatalf("replay frame of %d bytes (control: %v); want output of at most %d bytes", len(frame.Data), frame.IsControl, replayedChunkBytes)
			}
			replayed = append(replayed, frame.Data...)
		case <-time.After(waitSeconds * time.Second):
			t.Fatalf("the replay stopped after %d bytes; want %d", len(replayed), scrollbackBytes)
		}
	}
	if !bytes.Equal(replayed, printed[len(printed)-scrollbackBytes:]) {
		t.Fatal("the replay is not the newest 1,000,000 bytes printed")
	}
	select {
	case frame := <-viewing.frames:
		t.Fatalf("a further replay frame of %d bytes; want the replay to end at the scrollback size", len(frame.Data))
	case <-time.After(longerThanAWindow):
	}
}

func TestARunningShellRefusesARespawnAndASecondStart(t *testing.T) {
	runtime := startedRuntime(t)
	second := remoteShell{spawns: make(chan terminal.SpawnRequest, 2)}

	if runtime.Respawn(second, projectDirectory, nil) || runtime.Start(second, projectDirectory, nil) {
		t.Fatal("a running shell was spawned again")
	}
	if len(second.spawns) != 0 {
		t.Fatal("a spawn was requested for a running shell")
	}
}

func TestAShellIsRequestedOnlyForARuntimeThatAViewerWatches(t *testing.T) {
	runtime := terminal.NewRegistry().GetOrCreate(terminalID)
	shell := remoteShell{spawns: make(chan terminal.SpawnRequest, 1)}

	if runtime.Start(shell, projectDirectory, nil) || len(shell.spawns) != 0 {
		t.Fatal("a shell was requested with no viewer attached; its first output would reach the viewer as a replay")
	}

	viewing := attached(t, runtime)
	if !runtime.Start(shell, projectDirectory, nil) {
		t.Fatal("a watched runtime refused to start")
	}
	const firstPrompt = "\x1b]11;?\x07\x1b]8;;https://docs.example\x07docs\x1b]8;;\x07 $ "
	runtime.FeedOutput([]byte(firstPrompt))

	viewing.expect(false, firstPrompt)
}
