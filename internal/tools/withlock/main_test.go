package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const lockProbeVariable = "CUSTOMCODE_TEST_PROBE_LOCK"

const (
	probeFoundTheLockHeld = 0
	probeFoundTheLockFree = 3
	probeFailed           = 4
)

func TestMain(m *testing.M) {
	if path := os.Getenv(lockProbeVariable); path != "" {
		os.Exit(probe(path))
	}
	os.Exit(m.Run())
}

func probe(path string) (exitCode int) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return probeFailed
	}
	defer func() { _ = file.Close() }()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	switch {
	case err == nil:
		return probeFoundTheLockFree
	case errors.Is(err, syscall.EWOULDBLOCK):
		return probeFoundTheLockHeld
	default:
		return probeFailed
	}
}

func probeCommand(t *testing.T, lockPath string) []string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(lockProbeVariable, lockPath)
	return []string{lockPath, executable}
}

func TestTheCommandRunsWhileTheLockIsHeldAndTheLockIsFreeAfterwards(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "build.lock")

	if exitCode := run(probeCommand(t, lockPath)); exitCode != probeFoundTheLockHeld {
		t.Fatalf("the command saw exit code %d; want %d, the lock held while it ran", exitCode, probeFoundTheLockHeld)
	}

	if exitCode := probe(lockPath); exitCode != probeFoundTheLockFree {
		t.Fatalf("after the command the probe answered %d; want %d, the lock free", exitCode, probeFoundTheLockFree)
	}
}

func TestTheExitCodeOfTheCommandIsPassedOn(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "build.lock")

	if exitCode := run([]string{lockPath, "sh", "-c", "exit 7"}); exitCode != 7 {
		t.Fatalf("exit code = %d; want the command's 7", exitCode)
	}
}

func TestACommandThatCannotBeStartedIsAFailure(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "build.lock")

	if exitCode := run([]string{lockPath, filepath.Join(t.TempDir(), "no-such-command")}); exitCode != failureExitCode {
		t.Fatalf("exit code = %d; want %d", exitCode, failureExitCode)
	}
	if exitCode := run([]string{lockPath}); exitCode != usageExitCode {
		t.Fatalf("exit code without a command = %d; want %d", exitCode, usageExitCode)
	}
}
