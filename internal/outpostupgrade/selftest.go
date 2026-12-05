package outpostupgrade

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/creack/pty"
)

const (
	selfTestShell          = "/bin/sh"
	selfTestEcho           = "customcode-self-test"
	selfTestPTYWaitSeconds = 10
	selfTestOutputBytes    = 4096
)

func SelfTest(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, selfTestPTYWaitSeconds*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, selfTestShell, "-c", "echo "+selfTestEcho)
	master, err := pty.Start(command)
	if err != nil {
		return fmt.Errorf("start a shell on a PTY: %w", err)
	}
	defer func() { _ = master.Close() }()
	found := make(chan bool, 1)
	go func() {
		var output []byte
		chunk := make([]byte, selfTestOutputBytes)
		for len(output) < selfTestOutputBytes {
			count, err := master.Read(chunk)
			output = append(output, chunk[:count]...)
			if bytes.Contains(output, []byte(selfTestEcho)) {
				found <- true
				return
			}
			if err != nil {
				break
			}
		}
		found <- false
	}()
	var echoed bool
	select {
	case echoed = <-found:
	case <-ctx.Done():
	}
	_ = command.Wait()
	if !echoed {
		return errors.New("a shell on a PTY did not echo the test line")
	}
	return nil
}
