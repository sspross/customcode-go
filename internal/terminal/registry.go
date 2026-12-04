package terminal

import "sync"

const ScrollbackBytes = 1_000_000

type Registry struct {
	lock     sync.Mutex
	runtimes map[int]*Runtime
}

func NewRegistry() *Registry {
	return &Registry{runtimes: map[int]*Runtime{}}
}

func (registry *Registry) GetOrCreate(terminalID int) *Runtime {
	registry.lock.Lock()
	defer registry.lock.Unlock()
	runtime, held := registry.runtimes[terminalID]
	if !held {
		runtime = newRuntime(ScrollbackBytes)
		registry.runtimes[terminalID] = runtime
	}
	return runtime
}

func (registry *Registry) Get(terminalID int) (runtime *Runtime, held bool) {
	registry.lock.Lock()
	defer registry.lock.Unlock()
	runtime, held = registry.runtimes[terminalID]
	return runtime, held
}

func (registry *Registry) Close(terminalID int) {
	registry.lock.Lock()
	runtime, held := registry.runtimes[terminalID]
	delete(registry.runtimes, terminalID)
	registry.lock.Unlock()
	if held {
		runtime.close()
	}
}
