package outposttunnel_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outposttunnel"
)

const (
	stepWaitSeconds   = 10
	orphanWaitSeconds = 5
)

func shellStep(script string) outposttunnel.Step {
	return outposttunnel.Step{
		Label:       "code tunnel probe",
		Argv:        []string{"/bin/sh", "-c", script},
		Environment: os.Environ(),
		Timeout:     stepWaitSeconds * time.Second,
	}
}

func TestAStepReturnsStdoutAndStderrMergedAndTrimmed(t *testing.T) {
	output, err := shellStep("echo one; echo two >&2; echo three").Run(context.Background())
	if err != nil || output != "one\ntwo\nthree" {
		t.Fatalf("output %q, error %v", output, err)
	}
}

func TestAStepThatExitsNonZeroFailsWithItsLabelExitCodeAndOutput(t *testing.T) {
	_, err := shellStep("echo no such unit >&2; exit 3").Run(context.Background())
	if err == nil || err.Error() != "code tunnel probe exited 3: no such unit" {
		t.Fatalf("error = %v", err)
	}
}

func TestAStepKeepsOnlyTheEndOfALongOutput(t *testing.T) {
	output, err := shellStep("i=0; while [ $i -lt 2000 ]; do echo line-$i-0123456789; i=$((i+1)); done; echo the-end").Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(output) > 16_000 || !strings.HasSuffix(output, "the-end") || strings.Contains(output, "line-0-") {
		t.Fatalf("kept %d bytes ending in %q", len(output), output[max(0, len(output)-20):])
	}
}

func TestAStepThatCannotStartSaysSo(t *testing.T) {
	step := shellStep("")
	step.Argv = []string{filepath.Join(t.TempDir(), "code"), "tunnel"}
	_, err := step.Run(context.Background())
	if err == nil || !strings.HasPrefix(err.Error(), "code tunnel probe could not start: ") {
		t.Fatalf("error = %v", err)
	}
}

func waitUntilGone(t *testing.T, pidFile string) {
	t.Helper()
	pid, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(orphanWaitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join("/proc", strings.TrimSpace(string(pid)))); os.IsNotExist(err) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the step's child process %s is still running", strings.TrimSpace(string(pid)))
}

func TestAStepThatOutlivesItsTimeoutIsKilledWithItsChildren(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	step := shellStep("echo waiting for the browser; sleep 600 & echo $! > " + pidFile + "; wait")
	step.Timeout = 300 * time.Millisecond

	_, err := step.Run(context.Background())
	if err == nil || err.Error() != "code tunnel probe timed out after 300ms: waiting for the browser" {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat("/proc/self"); statErr == nil {
		waitUntilGone(t, pidFile)
	}
}

func TestAStepAbandonedThroughItsContextIsKilledAndReportsThat(t *testing.T) {
	ctx, abandon := context.WithCancel(context.Background())
	step := shellStep("echo started; sleep 600")
	step.OnOutput = func(string) { abandon() }

	started := time.Now()
	_, err := step.Run(ctx)
	if !errors.Is(err, outposttunnel.ErrStepAbandoned) || err.Error() != "code tunnel probe was abandoned" {
		t.Fatalf("error = %v", err)
	}
	if time.Since(started) > stepWaitSeconds*time.Second {
		t.Fatal("the abandoned step ran to its timeout")
	}
}

func TestAStepHandsItsWatcherCompleteLinesOnly(t *testing.T) {
	var watched []string
	step := shellStep("printf 'use code AB'; sleep 0.2; printf 'CD-1234\\n'; sleep 0.2; printf 'trailing'")
	step.OnOutput = func(completeLines string) { watched = append(watched, completeLines) }

	output, err := step.Run(context.Background())
	if err != nil || output != "use code ABCD-1234\ntrailing" {
		t.Fatalf("output %q, error %v", output, err)
	}
	for _, lines := range watched {
		if lines != "use code ABCD-1234\n" {
			t.Fatalf("the watcher saw %q", lines)
		}
	}
	if len(watched) == 0 {
		t.Fatal("the watcher saw nothing")
	}
}
