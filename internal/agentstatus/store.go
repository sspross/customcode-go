package agentstatus

import (
	"sync"

	"github.com/sspross/customcode-go/internal/agentstate"
	"github.com/sspross/customcode-go/internal/outposthub"
)

type machineStates struct {
	reportedOver *outposthub.Connection
	shownBy      map[uint32]agentstate.Shown
}

type liveStore struct {
	lock      sync.Mutex
	ofMachine map[int]*machineStates
}

type reportedState struct {
	machineID  int
	terminalID uint32
	shown      agentstate.Shown
}

var (
	storesLock  sync.Mutex
	storesByHub = map[*outposthub.Hub]*liveStore{}
)

func storeOf(hub *outposthub.Hub) *liveStore {
	storesLock.Lock()
	defer storesLock.Unlock()
	if live, known := storesByHub[hub]; known {
		return live
	}
	live := &liveStore{ofMachine: map[int]*machineStates{}}
	storesByHub[hub] = live
	return live
}

func (live *liveStore) show(connection *outposthub.Connection, terminalID uint32, shown agentstate.Shown) {
	live.lock.Lock()
	defer live.lock.Unlock()
	machineID := connection.MachineID()
	states, held := live.ofMachine[machineID]
	if !held || states.reportedOver != connection {
		states = &machineStates{reportedOver: connection, shownBy: map[uint32]agentstate.Shown{}}
		live.ofMachine[machineID] = states
	}
	if shown == agentstate.None {
		delete(states.shownBy, terminalID)
		return
	}
	states.shownBy[terminalID] = shown
}

func (live *liveStore) clearReportsOver(connection *outposthub.Connection) {
	live.lock.Lock()
	defer live.lock.Unlock()
	if states, held := live.ofMachine[connection.MachineID()]; held && states.reportedOver == connection {
		delete(live.ofMachine, connection.MachineID())
	}
}

func (live *liveStore) forget(machineID int, terminalID uint32) {
	live.lock.Lock()
	defer live.lock.Unlock()
	if states, held := live.ofMachine[machineID]; held {
		delete(states.shownBy, terminalID)
	}
}

func (live *liveStore) reportedOverCurrentConnections(hub *outposthub.Hub) []reportedState {
	live.lock.Lock()
	defer live.lock.Unlock()
	var reported []reportedState
	for machineID, states := range live.ofMachine {
		if current, connected := hub.Connection(machineID); !connected || current != states.reportedOver {
			continue
		}
		for terminalID, shown := range states.shownBy {
			reported = append(reported, reportedState{machineID: machineID, terminalID: terminalID, shown: shown})
		}
	}
	return reported
}
