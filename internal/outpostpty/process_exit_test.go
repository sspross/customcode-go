package outpostpty_test

import (
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpostpty"
)

const (
	exitWaitSeconds        = 10
	noCallbackMilliseconds = 300
)

func startSleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	sleeper := exec.Command("sleep", "600")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = sleeper.Process.Kill()
		_ = sleeper.Wait()
	})
	return sleeper
}

func TestWatchProcessExitCallsBackOnceTheProcessIsKilled(t *testing.T) {
	sleeper := startSleeper(t)
	exited := make(chan struct{})
	stop, err := outpostpty.WatchProcessExit(sleeper.Process.Pid, func() { close(exited) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	select {
	case <-exited:
		t.Fatal("called back while the process was running")
	case <-time.After(noCallbackMilliseconds * time.Millisecond):
	}

	if err := sleeper.Process.Kill(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-exited:
	case <-time.After(exitWaitSeconds * time.Second):
		t.Fatal("no callback after the process was killed")
	}
}

func TestAStoppedWatchNeverCallsBack(t *testing.T) {
	sleeper := startSleeper(t)
	exited := make(chan struct{})
	stop, err := outpostpty.WatchProcessExit(sleeper.Process.Pid, func() { close(exited) })
	if err != nil {
		t.Fatal(err)
	}

	stop()
	stop()
	if err := sleeper.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = sleeper.Wait()

	select {
	case <-exited:
		t.Fatal("called back after the watch was stopped")
	case <-time.After(noCallbackMilliseconds * time.Millisecond):
	}
}

func TestWatchingAProcessThatIsGoneSaysSo(t *testing.T) {
	short := exec.Command("true")
	if err := short.Run(); err != nil {
		t.Fatal(err)
	}

	stop, err := outpostpty.WatchProcessExit(short.Process.Pid, func() {})

	if !errors.Is(err, outpostpty.ErrProcessGone) {
		if err == nil {
			stop()
		}
		t.Fatalf("got %v, want %v", err, outpostpty.ErrProcessGone)
	}
}
