package outpostpty

import (
	"io"
	"sync"
)

type inputQueue struct {
	lock      sync.Mutex
	pending   []byte
	wake      chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func newInputQueue() *inputQueue {
	return &inputQueue{wake: make(chan struct{}, 1), closed: make(chan struct{})}
}

func (queue *inputQueue) add(data []byte) {
	queue.lock.Lock()
	queue.pending = append(queue.pending, data...)
	queue.lock.Unlock()
	select {
	case queue.wake <- struct{}{}:
	default:
	}
}

func (queue *inputQueue) take() []byte {
	queue.lock.Lock()
	defer queue.lock.Unlock()
	taken := queue.pending
	queue.pending = nil
	return taken
}

func (queue *inputQueue) close() {
	queue.closeOnce.Do(func() { close(queue.closed) })
}

func (queue *inputQueue) writeInto(destination io.Writer) {
	for {
		select {
		case <-queue.wake:
		case <-queue.closed:
			return
		}
		_, _ = destination.Write(queue.take())
	}
}
