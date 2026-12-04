package terminalsocket

import "sync"

type bindings struct {
	lock      sync.Mutex
	machineOf map[uint32]int
}

func newBindings() *bindings {
	return &bindings{machineOf: map[uint32]int{}}
}

func (bound *bindings) bind(terminalID uint32, machineID int) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	bound.machineOf[terminalID] = machineID
}

func (bound *bindings) release(terminalID uint32) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	delete(bound.machineOf, terminalID)
}

func (bound *bindings) isBoundTo(terminalID uint32, machineID int) bool {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	boundMachineID, isBound := bound.machineOf[terminalID]
	return isBound && boundMachineID == machineID
}
