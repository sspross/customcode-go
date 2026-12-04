package outpostpty

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	readChunkBytes      = 65536
	minWindowCells      = 1
	maxWindowCells      = 65535
	defaultCols         = 80
	defaultRows         = 24
	hangUpGraceSeconds  = 2
	loginShellArgument  = "-l"
	noSuchDirectoryText = "no such directory: "
)

type terminal struct {
	id      uint32
	manager *Manager
	command *exec.Cmd
	master  *os.File
	ctx     context.Context
	cancel  context.CancelFunc
	reaped  chan struct{}
	flow    flowGate
	input   *inputQueue

	sendLock sync.Mutex
	silenced bool
}

func windowSize(cols, rows int) *pty.Winsize {
	return &pty.Winsize{Cols: windowCells(cols), Rows: windowCells(rows)}
}

func windowCells(cells int) uint16 {
	return uint16(min(max(cells, minWindowCells), maxWindowCells))
}

func (manager *Manager) start(spawn wire.Spawn, directory string) (*terminal, error) {
	own := manager.environ()
	ctx, cancel := context.WithCancel(context.Background())
	command := exec.CommandContext(ctx, shellOf(own), loginShellArgument)
	command.Dir = directory
	command.Env = composeEnv(own, spawn.Env, manager.homeDirectory, manager.activeEndpoint())
	command.Cancel = func() error { return hangUpProcessGroup(command.Process.Pid) }
	cols, rows := spawn.Cols, spawn.Rows
	if cols <= 0 {
		cols = defaultCols
	}
	if rows <= 0 {
		rows = defaultRows
	}
	master, err := pty.StartWithSize(command, windowSize(cols, rows))
	if err != nil {
		cancel()
		return nil, err
	}
	return &terminal{
		id:      spawn.TerminalID,
		manager: manager,
		command: command,
		master:  master,
		ctx:     ctx,
		cancel:  cancel,
		reaped:  make(chan struct{}),
		input:   newInputQueue(),
	}, nil
}

func hangUpProcessGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGHUP)
	_ = syscall.Kill(-pid, syscall.SIGCONT)
	return err
}

func (terminal *terminal) run() {
	go terminal.input.writeInto(terminal.master)
	go terminal.pumpOutputThenReportExit()
}

func (terminal *terminal) pumpOutputThenReportExit() {
	defer close(terminal.reaped)
	chunk := make([]byte, readChunkBytes)
	for {
		count, err := terminal.master.Read(chunk)
		if count > 0 && terminal.flow.waitUntilFlowing(terminal.ctx) {
			terminal.sendOutput(chunk[:count])
		}
		if err != nil {
			break
		}
	}
	_ = terminal.command.Wait()
	terminal.input.close()
	_ = terminal.master.Close()
	terminal.reportExit(exitCodeOf(terminal.command.ProcessState))
	terminal.cancel()
}

func exitCodeOf(state *os.ProcessState) *int {
	if state == nil || !state.Exited() {
		return nil
	}
	code := state.ExitCode()
	return &code
}

func (terminal *terminal) sendOutput(output []byte) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.silenced {
		return
	}
	if session := terminal.manager.currentSession(); session != nil {
		_ = session.SendFrame(terminal.ctx, terminal.id, output)
	}
}

func (terminal *terminal) reportExit(exitCode *int) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.silenced {
		return
	}
	terminal.silenced = true
	if session := terminal.manager.currentSession(); session != nil {
		_ = session.Send(terminal.ctx, wire.Exit{TerminalID: terminal.id, ExitCode: exitCode})
	}
	terminal.manager.forget(terminal)
}

func (terminal *terminal) endSilently() {
	terminal.cancel()
	terminal.sendLock.Lock()
	terminal.silenced = true
	terminal.sendLock.Unlock()
	terminal.input.close()
	_ = terminal.master.Close()
	go terminal.killUnlessReapedInTime()
}

func (terminal *terminal) killUnlessReapedInTime() {
	grace := time.NewTimer(hangUpGraceSeconds * time.Second)
	defer grace.Stop()
	select {
	case <-terminal.reaped:
	case <-grace.C:
		_ = syscall.Kill(-terminal.command.Process.Pid, syscall.SIGKILL)
	}
}

func (terminal *terminal) resize(cols, rows int) {
	_ = pty.Setsize(terminal.master, windowSize(cols, rows))
}
