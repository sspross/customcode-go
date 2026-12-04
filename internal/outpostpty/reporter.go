package outpostpty

import (
	"errors"

	"golang.org/x/sys/unix"

	"github.com/sspross/customcode-go/internal/agentstate"
)

var errProcessGone = errors.New("outpostpty: the process is gone")

type reporterWatch struct {
	stop func()
}

func (terminal *terminal) foregroundProcessGroup() (processGroup int, err error) {
	connection, err := terminal.master.SyscallConn()
	if err != nil {
		return 0, err
	}
	var ioctlErr error
	if err := connection.Control(func(master uintptr) {
		processGroup, ioctlErr = unix.IoctlGetInt(int(master), unix.TIOCGPGRP)
	}); err != nil {
		return 0, err
	}
	return processGroup, ioctlErr
}

func (terminal *terminal) followReporter() {
	terminal.stopFollowingReporter()
	if terminal.agentState.Shown() == agentstate.None {
		return
	}
	processGroup, err := terminal.foregroundProcessGroup()
	if err != nil || processGroup <= 0 || processGroup == terminal.command.Process.Pid {
		return
	}
	watch := &reporterWatch{}
	stop, err := watchProcessExit(processGroup, func() { terminal.reporterEnded(watch) })
	if errors.Is(err, errProcessGone) {
		terminal.clearAgentState()
		return
	}
	if err != nil {
		terminal.manager.logger.Warn("cannot watch the reporting process", "terminal_id", terminal.id, "error", err)
		return
	}
	watch.stop = stop
	terminal.reporter = watch
}

func (terminal *terminal) stopFollowingReporter() {
	if terminal.reporter != nil {
		terminal.reporter.stop()
		terminal.reporter = nil
	}
}

func (terminal *terminal) reporterEnded(watch *reporterWatch) {
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	if terminal.reporter != watch || terminal.endedSilently() {
		return
	}
	terminal.reporter = nil
	terminal.clearAgentState()
}

func (terminal *terminal) clearAgentState() {
	if shown, changed := terminal.agentState.ReporterEnded(); changed {
		terminal.reportAgentState(terminal.ctx, terminal.manager.connectedSession(), shown)
	}
}
