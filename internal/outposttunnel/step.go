package outposttunnel

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	outputCapBytes   = 16_000
	pipeDrainSeconds = 5
)

var ErrStepAbandoned = errors.New("was abandoned")

type Step struct {
	Label       string
	Argv        []string
	Environment []string
	Timeout     time.Duration
	OnOutput    func(completeLines string)
}

func (step Step) Run(ctx context.Context) (string, error) {
	stepCtx, cancel := context.WithTimeout(ctx, step.Timeout)
	defer cancel()
	command := exec.CommandContext(stepCtx, step.Argv[0], step.Argv[1:]...)
	command.Env = step.Environment
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = pipeDrainSeconds * time.Second
	output := &watchedOutput{onOutput: step.OnOutput}
	command.Stdout, command.Stderr = output, output
	err := command.Run()
	output.stopWatching()
	text := strings.TrimSpace(output.text())
	var exited *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s %w", step.Label, ErrStepAbandoned)
	case stepCtx.Err() != nil:
		return "", errors.New(strings.TrimSuffix(fmt.Sprintf("%s timed out after %s: %s", step.Label, step.Timeout, text), ": "))
	case errors.As(err, &exited):
		return "", fmt.Errorf("%s exited %d: %s", step.Label, exited.ExitCode(), text)
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return "", fmt.Errorf("%s could not start: %w", step.Label, err)
	}
	return text, nil
}

type watchedOutput struct {
	lock     sync.Mutex
	kept     []byte
	onOutput func(completeLines string)
}

func (output *watchedOutput) Write(written []byte) (int, error) {
	output.lock.Lock()
	output.kept = append(output.kept, written...)
	if excess := len(output.kept) - outputCapBytes; excess > 0 {
		output.kept = output.kept[excess:]
	}
	watch := output.onOutput
	completeLines := ""
	if lastLineEnd := strings.LastIndexByte(string(output.kept), '\n'); lastLineEnd >= 0 {
		completeLines = strings.ToValidUTF8(string(output.kept[:lastLineEnd+1]), "")
	}
	output.lock.Unlock()
	if watch != nil && completeLines != "" {
		watch(completeLines)
	}
	return len(written), nil
}

func (output *watchedOutput) stopWatching() {
	output.lock.Lock()
	defer output.lock.Unlock()
	output.onOutput = nil
}

func (output *watchedOutput) text() string {
	output.lock.Lock()
	defer output.lock.Unlock()
	return strings.ToValidUTF8(string(output.kept), "")
}
