//go:build darwin

package outpostpty

import (
	"errors"
	"sync"

	"golang.org/x/sys/unix"
)

const stopWatchingIdent = 1

func watchProcessExit(pid int, exited func()) (stop func(), err error) {
	queue, err := unix.Kqueue()
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(queue)
	if pid <= 0 {
		_ = unix.Close(queue)
		return nil, errProcessGone
	}
	watched := []unix.Kevent_t{
		{Ident: stopWatchingIdent, Filter: unix.EVFILT_USER, Flags: unix.EV_ADD | unix.EV_CLEAR},
		{Ident: uint64(pid), Filter: unix.EVFILT_PROC, Flags: unix.EV_ADD | unix.EV_ONESHOT, Fflags: unix.NOTE_EXIT},
	}
	if _, err := unix.Kevent(queue, watched, nil, nil); err != nil {
		_ = unix.Close(queue)
		if errors.Is(err, unix.ESRCH) {
			return nil, errProcessGone
		}
		return nil, err
	}
	var queueLock sync.Mutex
	queueClosed := false
	go func() {
		sawExit := nextEventIsTheExit(queue)
		queueLock.Lock()
		queueClosed = true
		_ = unix.Close(queue)
		queueLock.Unlock()
		if sawExit {
			exited()
		}
	}()
	return func() {
		queueLock.Lock()
		defer queueLock.Unlock()
		if queueClosed {
			return
		}
		trigger := []unix.Kevent_t{{Ident: stopWatchingIdent, Filter: unix.EVFILT_USER, Fflags: unix.NOTE_TRIGGER}}
		_, _ = unix.Kevent(queue, trigger, nil, nil)
	}, nil
}

func nextEventIsTheExit(queue int) bool {
	events := make([]unix.Kevent_t, 1)
	for {
		count, err := unix.Kevent(queue, nil, events, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err == nil && count == 1 && events[0].Filter == unix.EVFILT_PROC
	}
}
