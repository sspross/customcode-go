package outpostpty

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/sspross/customcode-go/internal/agentstate"
	"github.com/sspross/customcode-go/internal/osc7501"
	"github.com/sspross/customcode-go/internal/outpost"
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

	exited        atomic.Bool
	killed        atomic.Bool
	exitAnnounced bool

	sendLock    sync.Mutex
	silenced    bool
	liveSession *outpost.Session
	buffer      ringBuffer
	exitCode    *int
	reports     osc7501.Parser
	agentState  agentstate.Terminal
	reporter    *reporterWatch
}

func windowSize(cols, rows int) *pty.Winsize {
	return &pty.Winsize{Cols: windowCells(cols), Rows: windowCells(rows)}
}

func windowCells(cells int) uint16 {
	return uint16(min(max(cells, minWindowCells), maxWindowCells))
}

func (manager *Manager) start(session *outpost.Session, spawn wire.Spawn, directory string) (*terminal, error) {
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

		liveSession: session,
		buffer:      newRingBuffer(spawn.ScrollbackBytes),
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
	if terminal.endedSilently() {
		return
	}
	terminal.forward(output)
	reportedSinceFollowing := false
	for _, event := range terminal.reports.Feed(output) {
		if event.Kind == osc7501.Query {
			terminal.input.add([]byte(osc7501.Reply))
			continue
		}
		reportedSinceFollowing = true
		if shown, changed := terminal.agentState.Apply(event); changed {
			terminal.followReporter()
			reportedSinceFollowing = false
			if terminal.agentState.Shown() == shown {
				terminal.reportAgentState(terminal.ctx, terminal.manager.connectedSession(), shown)
			}
		}
	}
	if reportedSinceFollowing {
		terminal.followReporter()
	}
}

func (terminal *terminal) reportAgentState(ctx context.Context, session *outpost.Session, shown agentstate.Shown) {
	if session != nil {
		_ = session.Send(ctx, wire.AgentState{TerminalID: terminal.id, State: string(shown)})
	}
}

func (terminal *terminal) reportAgentStateAgain(ctx context.Context, session *outpost.Session) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.endedSilently() {
		return
	}
	if shown := terminal.agentState.Shown(); shown != agentstate.None {
		terminal.reportAgentState(ctx, session, shown)
	}
}

func (terminal *terminal) forward(output []byte) {
	if terminal.liveSession != nil {
		if terminal.liveSession.SendFrame(terminal.ctx, terminal.id, output) == nil {
			return
		}
		terminal.liveSession = nil
	}
	terminal.buffer.append(output)
}

func (terminal *terminal) reportExit(exitCode *int) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.endedSilently() {
		return
	}
	terminal.stopFollowingReporter()
	terminal.clearAgentState()
	terminal.exitCode = exitCode
	terminal.exited.Store(true)
	if terminal.liveSession == nil {
		return
	}
	if terminal.sendExit(terminal.ctx, terminal.liveSession) != nil {
		terminal.liveSession = nil
	}
}

func (terminal *terminal) sendExit(ctx context.Context, session *outpost.Session) error {
	if err := session.Send(ctx, wire.Exit{TerminalID: terminal.id, ExitCode: terminal.exitCode}); err != nil {
		return err
	}
	terminal.silenced = true
	terminal.manager.forget(terminal)
	return nil
}

func (terminal *terminal) attach(ctx context.Context, session *outpost.Session) (replayedBytes int, err error) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.endedSilently() {
		return 0, nil
	}
	terminal.liveSession = nil
	held := terminal.buffer.held
	for start := 0; start < len(held); start += replayChunkBytes {
		if err := session.SendFrame(ctx, terminal.id, held[start:min(start+replayChunkBytes, len(held))]); err != nil {
			return 0, err
		}
	}
	if err := session.Send(ctx, wire.AttachDone{TerminalID: terminal.id}); err != nil {
		return 0, err
	}
	terminal.buffer.clear()
	if terminal.exited.Load() {
		return len(held), terminal.sendExit(ctx, session)
	}
	terminal.liveSession = session
	return len(held), nil
}

func (terminal *terminal) endedSilently() bool {
	return terminal.silenced || terminal.killed.Load()
}

func (terminal *terminal) endSilently(ctx context.Context, session *outpost.Session) {
	terminal.killed.Store(true)
	terminal.cancel()
	terminal.sendLock.Lock()
	terminal.silenced = true
	terminal.stopFollowingReporter()
	if shown, changed := terminal.agentState.ReporterEnded(); changed {
		terminal.reportAgentState(ctx, session, shown)
	}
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
