//go:build linux

package outpostpty

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func watchProcessExit(pid int, exited func()) (stop func(), err error) {
	pidfd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil, errProcessGone
	}
	if err != nil {
		return nil, err
	}
	if err := unix.SetNonblock(pidfd, true); err != nil {
		_ = unix.Close(pidfd)
		return nil, err
	}
	handle := os.NewFile(uintptr(pidfd), "pidfd")
	connection, err := handle.SyscallConn()
	if err != nil {
		_ = handle.Close()
		return nil, err
	}
	go func() {
		waitErr := connection.Read(processHasExited)
		_ = handle.Close()
		if waitErr == nil {
			exited()
		}
	}()
	return func() { _ = handle.Close() }, nil
}

func processHasExited(pidfd uintptr) bool {
	descriptors := []unix.PollFd{{Fd: int32(pidfd), Events: unix.POLLIN}} //nolint:gosec // a file descriptor fits an int32
	for {
		ready, err := unix.Poll(descriptors, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err != nil || ready > 0
	}
}
