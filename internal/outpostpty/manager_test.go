package outpostpty_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestTypedInputReachesTheShellAndItsOutputComesBack(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})

	server.typeInto(7, "echo round-$((40+2))-trip\n")

	server.outputUntil(7, "round-42-trip")
}

func TestShellStartsInTheTildeExpandedDirectory(t *testing.T) {
	homeDirectory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(homeDirectory, "code", "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	server := startOutpost(t, machine{homeDirectory: homeDirectory})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: "~/code/app"})

	server.typeInto(7, "echo \"<$(pwd -P)>\"\n")

	server.outputUntil(7, "<"+homeDirectory+"/code/app>")
}

func TestShellIsALoginShell(t *testing.T) {
	homeDirectory := t.TempDir()
	if err := os.WriteFile(filepath.Join(homeDirectory, ".profile"), []byte("PROFILE_WAS=read\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := startOutpost(t, machine{homeDirectory: homeDirectory, environ: []string{"HOME=" + homeDirectory}})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: homeDirectory})

	server.typeInto(7, "echo \"<profile-$PROFILE_WAS>\"\n")

	server.outputUntil(7, "<profile-read>")
}

func TestEnvIsTheOutpostsOwnOverlaidWithTheExpandedSpawnValues(t *testing.T) {
	homeDirectory := t.TempDir()
	server := startOutpost(t, machine{
		homeDirectory: homeDirectory,
		environ:       []string{"KEPT=from-the-outpost", "REPLACED=from-the-outpost"},
	})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: homeDirectory, Env: map[string]string{
		"REPLACED":   "from-the-spawn",
		"SERVER_URL": wire.ActiveEndpointSentinel,
		"TILDE":      "~/.config/tool",
		"BARE_TILDE": "~",
		"HOME_VAR":   "$HOME/bin",
		"UNTOUCHED":  "a~b $HOME " + wire.ActiveEndpointSentinel,
	}})

	server.typeInto(7, "echo \"<$KEPT|$REPLACED|$SERVER_URL|$TILDE|$BARE_TILDE|$HOME_VAR|$UNTOUCHED>\"\n")

	want := "<from-the-outpost|from-the-spawn|" + server.URL + "|" + homeDirectory + "/.config/tool|" +
		homeDirectory + "|" + homeDirectory + "/bin|a~b $HOME __ACTIVE_ENDPOINT__>"
	server.outputUntil(7, want)
}

func TestMissingDirectoryFailsTheSpawnAndTheOutpostKeepsServing(t *testing.T) {
	server := startOutpost(t, machine{})
	missing := filepath.Join(t.TempDir(), "absent")

	server.send(wire.Spawn{TerminalID: 7, Dir: missing, Cols: 80, Rows: 24})

	got := server.nextMessage("the spawn_result")
	want := wire.SpawnResult{TerminalID: 7, OK: false, Error: "no such directory: " + missing}
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	server.assertStillServing()
	server.spawn(wire.Spawn{TerminalID: 8, Dir: t.TempDir()})
	server.typeInto(8, "echo still-$((1+1))-serving\n")
	server.outputUntil(8, "still-2-serving")
}

func TestShellStartsAtTheSpawnSizeAndAResizeReachesThePTY(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Cols: 132, Rows: 43})
	server.typeInto(7, "echo \"<$(stty size)>\"\n")
	server.outputUntil(7, "<43 132>")

	server.send(wire.Resize{TerminalID: 7, Cols: 101, Rows: 37})
	server.assertStillServing()
	server.typeInto(7, "echo \"<$(stty size)>\"\n")

	server.outputUntil(7, "<37 101>")
}

func TestResizeIsClampedToTheWindowSizeRange(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})

	server.send(wire.Resize{TerminalID: 7, Cols: 70000, Rows: 0})
	server.assertStillServing()
	server.typeInto(7, "echo \"<$(stty size)>\"\n")

	server.outputUntil(7, "<1 65535>")
}

func TestKillEndsTheShellAndSendsNoExit(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	pid := server.shellPID(7)

	server.send(wire.Kill{TerminalID: 7})

	waitUntilReaped(t, pid)
	server.assertStillServing()
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("after the kill the Outpost sent %#v", arrived)
	}
	if got := server.manager.Terminals(); len(got) != 0 {
		t.Fatalf("terminals after the kill: %#v", got)
	}
}

func TestExitReportsTheCodeBehindTheLastOutputAndForgetsTheTerminal(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	if got, want := server.manager.Terminals(), (wire.HelloTerminals{{TerminalID: 7, Alive: true}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("terminals while the shell runs: %#v, want %#v", got, want)
	}

	server.typeInto(7, "seq 1 30000; echo last-$((40+2))-words; exit 3\n")

	var output strings.Builder
	var exit wire.Exit
	for {
		item := server.next("the exit")
		if item.message == nil {
			output.Write(item.output)
			continue
		}
		reported, isExit := item.message.(wire.Exit)
		if !isExit {
			t.Fatalf("got %#v, want the exit", item.message)
		}
		exit = reported
		break
	}
	if !strings.Contains(output.String(), "last-42-words") {
		t.Fatalf("the exit overtook the last output; tail: %q", tail(output.String()))
	}
	if exit.TerminalID != 7 || exit.ExitCode == nil || *exit.ExitCode != 3 {
		t.Fatalf("got %#v, want terminal 7 with exit code 3", exit)
	}
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("after the exit the Outpost sent %#v", arrived)
	}
	if got := server.manager.Terminals(); len(got) != 0 {
		t.Fatalf("terminals after the exit: %#v", got)
	}
	server.typeInto(7, "echo into-the-void\n")
	server.send(wire.Resize{TerminalID: 7, Cols: 10, Rows: 10})
	server.send(wire.Kill{TerminalID: 7})
	server.assertStillServing()
}

func tail(text string) string {
	const tailBytes = 200
	if len(text) <= tailBytes {
		return text
	}
	return text[len(text)-tailBytes:]
}

func TestExitByASignalReportsNoCode(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})

	server.typeInto(7, "kill -KILL $$\n")

	for {
		item := server.next("the exit")
		if item.message == nil {
			continue
		}
		exit, isExit := item.message.(wire.Exit)
		if !isExit || exit.TerminalID != 7 || exit.ExitCode != nil {
			t.Fatalf("got %#v, want the exit of terminal 7 without a code", item.message)
		}
		return
	}
}

func TestPauseStopsOutputAndResumeRestartsIt(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.typeInto(7, "stty -echo; echo ready-$((1+1))\n")
	server.outputUntil(7, "ready-2")
	server.quietPeriod()

	server.send(wire.Pause{TerminalID: 7})
	server.assertStillServing()
	server.typeInto(7, "echo held-$((40+2))-back\n")
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		t.Fatalf("while paused the Outpost sent %#v", arrived)
	}

	server.send(wire.Resume{TerminalID: 7})

	server.outputUntil(7, "held-42-back")
}

func TestRespawnUnderTheSameIDReplacesTheShellAndTheOldExitIsNotReported(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Env: map[string]string{"GENERATION": "first"}})
	firstPID := server.shellPID(7)

	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Env: map[string]string{"GENERATION": "second"}})

	waitUntilReaped(t, firstPID)
	if arrived := server.quietPeriod(); len(arrived) != 0 {
		for _, item := range arrived {
			if item.message != nil {
				t.Fatalf("after the respawn the Outpost sent %#v", item.message)
			}
		}
	}
	server.typeInto(7, "echo \"<generation-$GENERATION>\"\n")
	server.outputUntil(7, "<generation-second>")
	if got, want := server.manager.Terminals(), (wire.HelloTerminals{{TerminalID: 7, Alive: true}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("terminals after the respawn: %#v, want %#v", got, want)
	}
}

func TestExitOfAShellThatWasAlreadyRespawnedLeavesTheNewShellRunning(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	firstPID := server.shellPID(7)
	server.typeInto(7, "trap '' HUP; echo armed-$((1+1)); sleep 0.3; exit 5\n")
	server.outputUntil(7, "armed-2")

	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Env: map[string]string{"GENERATION": "second"}})
	waitUntilReaped(t, firstPID)

	server.assertStillServing()
	server.typeInto(7, "echo \"<generation-$GENERATION>\"\n")
	server.outputUntil(7, "<generation-second>")
	for _, item := range server.quietPeriod() {
		if item.message != nil {
			t.Fatalf("the replaced shell's exit was reported: %#v", item.message)
		}
	}
}
