package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

const (
	usageExitCode   = 2
	failureExitCode = 1
	lockFileMode    = 0o600
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(arguments []string) (exitCode int) {
	if len(arguments) < 2 {
		fmt.Fprintln(os.Stderr, "usage: withlock <lock file> <command> [argument...]")
		return usageExitCode
	}
	held, err := lockedExclusively(arguments[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return failureExitCode
	}
	defer func() { _ = held.Close() }()
	untilStopped, stopListening := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopListening()
	command := exec.CommandContext(untilStopped, arguments[1], arguments[2:]...)
	command.Cancel = func() error { return command.Process.Signal(syscall.SIGTERM) }
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = command.Run()
	var exited *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exited) && exited.ExitCode() > 0:
		return exited.ExitCode()
	default:
		fmt.Fprintln(os.Stderr, err)
		return failureExitCode
	}
}

func lockedExclusively(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, lockFileMode)
	if err != nil {
		return nil, fmt.Errorf("open the lock file: %w", err)
	}
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, syscall.EINTR) {
			_ = file.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
	}
}
