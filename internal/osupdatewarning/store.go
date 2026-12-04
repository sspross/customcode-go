package osupdatewarning

import (
	"sync"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

type machineReport struct {
	reportedOver *outposthub.Connection
	report       wire.OSUpdates
}

type liveStore struct {
	lock      sync.Mutex
	ofMachine map[int]machineReport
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
	live := &liveStore{ofMachine: map[int]machineReport{}}
	storesByHub[hub] = live
	return live
}

func (live *liveStore) keep(connection *outposthub.Connection, report wire.OSUpdates) {
	live.lock.Lock()
	defer live.lock.Unlock()
	live.ofMachine[connection.MachineID()] = machineReport{reportedOver: connection, report: report}
}

func (live *liveStore) dropReportOver(connection *outposthub.Connection) {
	live.lock.Lock()
	defer live.lock.Unlock()
	if kept, held := live.ofMachine[connection.MachineID()]; held && kept.reportedOver == connection {
		delete(live.ofMachine, connection.MachineID())
	}
}

func (live *liveStore) reportedOverCurrentConnections(hub *outposthub.Hub) map[int]wire.OSUpdates {
	live.lock.Lock()
	defer live.lock.Unlock()
	reported := map[int]wire.OSUpdates{}
	for machineID, kept := range live.ofMachine {
		if current, connected := hub.Connection(machineID); connected && current == kept.reportedOver {
			reported[machineID] = kept.report
		}
	}
	return reported
}
