package outpostpty

func (manager *Manager) BufferedOutput(terminalID uint32) string {
	terminal := manager.serving(terminalID)
	if terminal == nil {
		return ""
	}
	terminal.sendLock.Lock()
	defer terminal.sendLock.Unlock()
	return string(terminal.buffer.held)
}

func WatchProcessExit(pid int, exited func()) (stop func(), err error) {
	return watchProcessExit(pid, exited)
}

var ErrProcessGone = errProcessGone
