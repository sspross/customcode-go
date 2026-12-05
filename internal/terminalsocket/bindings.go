package terminalsocket

import (
	"slices"
	"sync"

	"github.com/sspross/customcode-go/internal/outposthub"
)

type bindings struct {
	machineTurn sync.Mutex

	lock       sync.Mutex
	machineOf  map[uint32]int
	spawnedOn  map[uint32]*outposthub.Connection
	reattached map[int]*outposthub.Connection
	settled    map[int]*outposthub.Connection

	releaseHooks []func(machineID int)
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
	bound := &bindings{machineOf: map[uint32]int{}, spawnedOn: map[uint32]*outposthub.Connection{},
		reattached: map[int]*outposthub.Connection{},
		settled:    map[int]*outposthub.Connection{},
	}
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

func (bound *bindings) bind(terminalID uint32, machineID int) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	bound.machineOf[terminalID] = machineID
	delete(bound.spawnedOn, terminalID)
}

func (bound *bindings) bindSpawnedOn(terminalID uint32, connection *outposthub.Connection) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	bound.machineOf[terminalID] = connection.MachineID()
	bound.spawnedOn[terminalID] = connection
}

func (bound *bindings) wasSpawnedOn(terminalID uint32, connection *outposthub.Connection) bool {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	return bound.spawnedOn[terminalID] == connection
}

func (bound *bindings) release(terminalID uint32) {
	bound.lock.Lock()
	machineID, wasBound := bound.machineOf[terminalID]
	delete(bound.machineOf, terminalID)
	delete(bound.spawnedOn, terminalID)
	hooks := slices.Clone(bound.releaseHooks)
	bound.lock.Unlock()
	if !wasBound {
		return
	}
	for _, hook := range hooks {
		hook(machineID)
	}
}

func (bound *bindings) onRelease(hook func(machineID int)) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	bound.releaseHooks = append(bound.releaseHooks, hook)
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

func (bound *bindings) takeReattachOf(connection *outposthub.Connection) (taken bool) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	if bound.reattached[connection.MachineID()] == connection {
		return false
	}
	bound.reattached[connection.MachineID()] = connection
	return true
}

func (bound *bindings) noteReattachSettledOver(connection *outposthub.Connection) {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	bound.settled[connection.MachineID()] = connection
}

func (bound *bindings) reattachSettledOver(connection *outposthub.Connection) bool {
	bound.lock.Lock()
	defer bound.lock.Unlock()
	return bound.settled[connection.MachineID()] == connection
}
