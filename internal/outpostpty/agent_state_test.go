package outpostpty_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	replyInHex                = "1b5d373530313b3f1b5c"
	askTwiceAndRecordTheStdin = "stty raw; printf '\\033]7501;?\\007\\033]7501;?\\033\\\\'; " +
		"dd bs=1 count=20 2>/dev/null | od -An -tx1 | tr -d ' \\n' > stdin-in-hex; stty sane; touch done\n"
)

func recordedStdin(t *testing.T, directory string) string {
	t.Helper()
	waitUntilExists(t, filepath.Join(directory, "done"))
	recorded, err := os.ReadFile(filepath.Join(directory, "stdin-in-hex"))
	if err != nil {
		t.Fatal(err)
	}
	return string(recorded)
}

func TestEveryQueryIsAnsweredIntoThePTYWithExactlyTheReply(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)

	server.typeInto(7, askTwiceAndRecordTheStdin)

	if got, want := recordedStdin(t, directory), replyInHex+replyInHex; got != want {
		t.Fatalf("the child read %q, want %q", got, want)
	}
}

func TestAQueryIsAnsweredWithoutAServerConnection(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, waitForGo+askTwiceAndRecordTheStdin)
	server.assertStillServing()

	server.disconnect()
	touch(t, filepath.Join(directory, "go"))

	if got, want := recordedStdin(t, directory), replyInHex+replyInHex; got != want {
		t.Fatalf("the child read %q, want %q", got, want)
	}
}

const (
	reportWorking = "printf '\\033]7501;state=working:app=codex\\033\\\\'; "
	reportBlocked = "printf '\\033]7501;state=blocked:kind=permission:app=antigravity\\007'; "
)

func agentState(terminalID uint32, state string) wire.Message {
	return wire.AgentState{TerminalID: terminalID, State: state}
}

func messagesOf(arrived []received) []wire.Message {
	messages := []wire.Message{}
	for _, item := range arrived {
		if item.message != nil {
			messages = append(messages, item.message)
		}
	}
	return messages
}

func TestOutputReachesTheServerUnchangedAndEveryStateChangeArrivesInOrder(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.silenceEcho(7)

	server.typeInto(7, "printf 'a\\033]7501;state=working:app=codex\\033\\\\b"+
		"\\033]7501;state=blocked:app=claude-code:kind=permission\\007c"+
		"\\033]7501;state=blocked:app=codex:kind=question:id=startup/update\\033\\\\"+
		"\\033]7501;state=done:app=codex\\033\\\\d\\033]7501;state=clear\\033\\\\e-%s\\n' $((40+2))\n")

	var arrived []received
	var output strings.Builder
	for !strings.HasSuffix(output.String(), "e-42\r\n") {
		item := server.next("the end of the output")
		arrived = append(arrived, item)
		output.Write(item.output)
	}
	arrived = append(arrived, server.quietPeriod()...)
	wantOutput := "a\x1b]7501;state=working:app=codex\x1b\\b" +
		"\x1b]7501;state=blocked:app=claude-code:kind=permission\x07c" +
		"\x1b]7501;state=blocked:app=codex:kind=question:id=startup/update\x1b\\" +
		"\x1b]7501;state=done:app=codex\x1b\\d\x1b]7501;state=clear\x1b\\e-42\r\n"
	if output.String() != wantOutput {
		t.Errorf("output %q, want %q", output.String(), wantOutput)
	}
	want := []wire.Message{agentState(7, "working"), agentState(7, "blocked"), agentState(7, "idle"), agentState(7, "none")}
	if got := messagesOf(arrived); !reflect.DeepEqual(got, want) {
		t.Errorf("messages %#v, want %#v", got, want)
	}
}

func TestAReconnectReportsTheCurrentStateAgain(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.spawn(wire.Spawn{TerminalID: 8, Dir: t.TempDir()})
	server.silenceEcho(7)
	server.typeInto(7, reportWorking+"\n")
	if got, want := server.nextMessage("the state"), agentState(7, "working"); got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	server.disconnect()
	server.reconnect()

	want := []wire.Message{agentState(7, "working")}
	if got := messagesOf(server.quietPeriod()); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the reconnect the Outpost sent %#v, want %#v", got, want)
	}
}

func TestAStateReportedWhileDisconnectedIsTheOneTheServerHoldsAfterTheReconnect(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, "("+reportWorking+waitForGo+reportBlocked+"touch done; sleep 600)\n")
	if got, want := server.nextMessage("the state"), agentState(7, "working"); got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	server.disconnect()
	touch(t, filepath.Join(directory, "go"))
	waitUntilExists(t, filepath.Join(directory, "done"))
	server.reconnect()

	if got, want := server.nextMessage("the state"), agentState(7, "blocked"); got != want {
		if got != agentState(7, "working") {
			t.Fatalf("got %#v, want %#v", got, want)
		}
		if got := server.nextMessage("the state"); got != want {
			t.Fatalf("got %#v, want %#v", got, want)
		}
	}
	if got := messagesOf(server.quietPeriod()); len(got) != 0 {
		t.Fatalf("after the state the Outpost sent %#v", got)
	}
}

func TestShellExitClearsTheStateBeforeTheExitIsReported(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.silenceEcho(7)

	server.typeInto(7, reportWorking+"exit 0\n")

	want := []wire.Message{agentState(7, "working"), agentState(7, "none"), wire.Exit{TerminalID: 7, ExitCode: new(0)}}
	got := []wire.Message{server.nextMessage("the state"), server.nextMessage("the cleared state"), server.nextMessage("the exit")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("messages %#v, want %#v", got, want)
	}
}

func TestKillClearsTheState(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.silenceEcho(7)
	server.typeInto(7, reportWorking+"\n")
	if got, want := server.nextMessage("the state"), agentState(7, "working"); got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	server.send(wire.Kill{TerminalID: 7})

	if got, want := server.nextMessage("the cleared state"), agentState(7, "none"); got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if got := messagesOf(server.quietPeriod()); len(got) != 0 {
		t.Fatalf("after the kill the Outpost sent %#v", got)
	}
}

func TestRespawnClearsTheStateOfTheReplacedShell(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir()})
	server.silenceEcho(7)
	server.typeInto(7, reportWorking+"\n")
	if got, want := server.nextMessage("the state"), agentState(7, "working"); got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}

	server.send(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Cols: 80, Rows: 24})

	want := []wire.Message{agentState(7, "none"), wire.SpawnResult{TerminalID: 7, OK: true}}
	got := []wire.Message{server.nextMessage("the cleared state"), server.nextMessage("the spawn_result")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("messages %#v, want %#v", got, want)
	}
	server.disconnect()
	server.reconnect()
	if got := messagesOf(server.quietPeriod()); len(got) != 0 {
		t.Fatalf("the new shell reported no state, yet the reconnect sent %#v", got)
	}
}

func TestTheSpawnSetsNoProgramStatusVariableForPi(t *testing.T) {
	server := startOutpost(t, machine{})
	server.spawn(wire.Spawn{TerminalID: 7, Dir: t.TempDir(), Env: map[string]string{"CUSTOMCODE_TERMINAL_ID": "7"}})
	server.silenceEcho(7)

	server.typeInto(7, "echo \"[${PI_PROGRAM_STATUS-unset}]\"; env | grep -c -i -e program_status -e 7501\n")

	if got, want := server.outputUntil(7, "]\r\n0\r\n"), "[unset]\r\n0\r\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
