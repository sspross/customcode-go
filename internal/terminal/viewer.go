package terminal

import "sync"

type Send func(frame Frame) error

type Viewer struct {
	runtime *Runtime
	send    Send

	lock    sync.Mutex
	queue   []Frame
	ready   chan struct{}
	stopped chan struct{}
	stop    sync.Once
}

func newViewer(runtime *Runtime, send Send) *Viewer {
	return &Viewer{runtime: runtime, send: send, ready: make(chan struct{}, 1), stopped: make(chan struct{})}
}

func (viewer *Viewer) enqueue(frame Frame) {
	viewer.lock.Lock()
	viewer.queue = append(viewer.queue, frame)
	viewer.lock.Unlock()
	select {
	case viewer.ready <- struct{}{}:
	default:
	}
}

func (viewer *Viewer) backlog() int {
	viewer.lock.Lock()
	defer viewer.lock.Unlock()
	return len(viewer.queue)
}

func (viewer *Viewer) takeNext() (frame Frame, queued bool) {
	viewer.lock.Lock()
	defer viewer.lock.Unlock()
	if len(viewer.queue) == 0 {
		return Frame{}, false
	}
	frame = viewer.queue[0]
	viewer.queue[0] = Frame{}
	viewer.queue = viewer.queue[1:]
	return frame, true
}

func (viewer *Viewer) sendQueuedFrames() {
	for {
		select {
		case <-viewer.stopped:
			return
		case <-viewer.ready:
		}
		for {
			frame, queued := viewer.takeNext()
			if !queued {
				break
			}
			if err := viewer.send(frame); err != nil {
				return
			}
			viewer.runtime.noteDrained()
			select {
			case <-viewer.stopped:
				return
			default:
			}
		}
	}
}

func (viewer *Viewer) stopSending() {
	viewer.stop.Do(func() { close(viewer.stopped) })
}
