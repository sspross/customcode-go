package terminalsocket

import (
	"slices"
	"sync"

	"github.com/sspross/customcode-go/internal/outposthub"
)

type bindings struct {
	machineTurn sync.Mutex

	lock      sync.Mutex
	machineOf map[uint32]int
}

var (
	bindingsLock  sync.Mutex
	bindingsByHub = map[*outposthub.Hub]*bindings{}
)

func bindingsOf(hub *outposthub.Hub) *bindings {
	bindingsLock.Lock()
	defer bindingsLock.Unlock()
	if bound, known := bindingsByHub[hub]; known {
		return bound
	}
	bound := &bindings{machineOf: map[uint32]int{}}
	bindingsByHub[hub] = bound
	return bound
}

func (bound *bindings) terminalsOf(machineID int) []uint32 {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	var terminalIDs []uint32
	for terminalID, boundMachineID := range bound.machineOf {
		if boundMachineID == machineID {
			terminalIDs = append(terminalIDs, terminalID)
		}
	}
	slices.Sort(terminalIDs)
	return terminalIDs
}

func (bound *bindings) all() map[uint32]int {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	copied := make(map[uint32]int, len(bound.machineOf))
	for terminalID, machineID := range bound.machineOf {
		copied[terminalID] = machineID
	}
	return copied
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

func (bound *bindings) bindUnlessBound(terminalID uint32, machineID int) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	if _, isBound := bound.machineOf[terminalID]; !isBound {
		bound.machineOf[terminalID] = machineID
	}
}
