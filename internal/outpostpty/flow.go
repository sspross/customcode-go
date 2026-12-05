package outpostpty

import (
	"context"
	"sync"
)

type flowGate struct {
	lock    sync.Mutex
	paused  bool
	resumed chan struct{}
}

func (gate *flowGate) pause() {
	gate.lock.Lock()
	defer gate.lock.Unlock()
	if !gate.paused {
		gate.paused = true
		gate.resumed = make(chan struct{})
	}
}

func (gate *flowGate) resume() {
	gate.lock.Lock()
	defer gate.lock.Unlock()
	if gate.paused {
		gate.paused = false
		close(gate.resumed)
	}
}

func (gate *flowGate) waitUntilFlowing(ctx context.Context) bool {
	for {
		gate.lock.Lock()
		paused, resumed := gate.paused, gate.resumed
		gate.lock.Unlock()
		if !paused {
			return true
		}
		select {
		case <-resumed:
		case <-ctx.Done():
			return false
		}
	}
}
