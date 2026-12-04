package outpostpty_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	harnessReportVariable = "CUSTOMCODE_TEST_HARNESS_REPORTS"
	harnessPIDFile        = "harness-pid"
	harnessLeaveFile      = "leave"
)

func TestMain(m *testing.M) {
	if report := os.Getenv(harnessReportVariable); report != "" {
		reportThenStayUntilToldToLeave(report)
		return
	}
	os.Exit(m.Run())
}

func reportThenStayUntilToldToLeave(report string) {
	_, _ = fmt.Fprintf(os.Stdout, "\x1b]7501;%s\x1b\\", report)
	_ = os.WriteFile(harnessPIDFile+".partial", []byte(strconv.Itoa(os.Getpid())), 0o600)
	_ = os.Rename(harnessPIDFile+".partial", harnessPIDFile)
	for {
		if _, err := os.Stat(harnessLeaveFile); err == nil {
			_ = os.Remove(harnessLeaveFile)
			_ = os.Remove(harnessPIDFile)
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
}

func harnessReporting(t *testing.T, report string) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return harnessReportVariable + "='" + report + "' '" + executable + "'"
}

func harnessPID(t *testing.T, directory string) int {
	t.Helper()
	waitUntilExists(t, filepath.Join(directory, harnessPIDFile))
	content, err := os.ReadFile(filepath.Join(directory, harnessPIDFile))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(content))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func (server *stubServer) expectState(terminalID uint32, state string) {
	server.t.Helper()
	if got, want := server.nextMessage("the state "+state), agentState(terminalID, state); got != want {
		server.t.Fatalf("got %#v, want %#v", got, want)
	}
}

func (server *stubServer) expectNoFurtherMessage(after string) {
	server.t.Helper()
	if got := messagesOf(server.quietPeriod()); len(got) != 0 {
		server.t.Fatalf("after %s the Outpost sent %#v", after, got)
	}
}

func (server *stubServer) expectTheShellStillAnswers(terminalID uint32) {
	server.t.Helper()
	server.typeInto(terminalID, "echo alive-$((40+2))\n")
	var output strings.Builder
	for !strings.Contains(output.String(), "alive-42\r\n") {
		item := server.next("the shell's answer")
		if item.message != nil {
			server.t.Fatalf("got %#v while waiting for the shell's answer", item.message)
		}
		output.Write(item.output)
	}
}

func TestAHarnessKilledWhileWorkingLeavesNoState(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, harnessReporting(t, "state=working:app=codex")+"\n")
	server.expectState(7, "working")

	if err := syscall.Kill(harnessPID(t, directory), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}

	server.expectState(7, "none")
	server.expectTheShellStillAnswers(7)
	server.disconnect()
	server.reconnect()
	server.expectNoFurtherMessage("the reconnect")
}

func TestAHarnessLeavingAtIdleWithoutAClearLeavesNoState(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, harnessReporting(t, "state=idle:app=antigravity")+"; echo left-$?-$((40+2))\n")
	server.expectState(7, "idle")
	harnessPID(t, directory)
	server.expectNoFurtherMessage("the report of a Harness that stays")

	touch(t, filepath.Join(directory, harnessLeaveFile))

	var arrived []received
	var output strings.Builder
	for !strings.Contains(output.String(), "left-0-42\r\n") {
		item := server.next("the shell's line after the Harness left")
		arrived = append(arrived, item)
		output.Write(item.output)
	}
	arrived = append(arrived, server.quietPeriod()...)
	want := []wire.Message{agentState(7, "none")}
	if got := messagesOf(arrived); !reflect.DeepEqual(got, want) {
		t.Fatalf("messages %#v, want %#v", got, want)
	}
}

func TestASecondHarnessInTheSameShellSetsAStateAgain(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, harnessReporting(t, "state=working:app=codex")+"\n")
	server.expectState(7, "working")
	harnessPID(t, directory)
	touch(t, filepath.Join(directory, harnessLeaveFile))
	server.expectState(7, "none")

	server.typeInto(7, harnessReporting(t, "state=blocked:kind=permission:app=pi")+"\n")

	server.expectState(7, "blocked")
	second := harnessPID(t, directory)
	server.expectNoFurtherMessage("the second Harness's report")
	if err := syscall.Kill(second, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	server.expectState(7, "none")
}

func TestAHarnessStartedThroughAWrapperIsFollowedToItsEnd(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, "sh -c \""+harnessReporting(t, "state=working:app=opencode")+"; true\"\n")
	server.expectState(7, "working")
	harnessPID(t, directory)
	server.expectNoFurtherMessage("the report of a wrapped Harness that stays")

	touch(t, filepath.Join(directory, harnessLeaveFile))

	server.expectState(7, "none")
}

func TestASuspendedHarnessKeepsItsStateUntilItEnds(t *testing.T) {
	server := startOutpost(t, machine{})
	directory := t.TempDir()
	server.spawn(wire.Spawn{TerminalID: 7, Dir: directory})
	server.silenceEcho(7)
	server.typeInto(7, harnessReporting(t, "state=working:app=codex")+"\n")
	server.expectState(7, "working")
	suspended := harnessPID(t, directory)

	server.typeInto(7, "\x1a")
	server.expectTheShellStillAnswers(7)
	server.expectNoFurtherMessage("the suspension")

	if err := syscall.Kill(suspended, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	server.expectState(7, "none")
}
