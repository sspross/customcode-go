package configsync

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"github.com/sspross/customcode-go/internal/outposthub"
)

const syncIDBytes = 16

type pendingSync struct {
	connection *outposthub.Connection
	machineID  int
	harnessKey string
	tarBytes   []byte
}

type pendingSyncs struct {
	lock sync.Mutex
	byID map[string]pendingSync
}

func newPendingSyncs() *pendingSyncs {
	return &pendingSyncs{byID: map[string]pendingSync{}}
}

func newSyncID() string {
	random := make([]byte, syncIDBytes)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random)
}

func (pending *pendingSyncs) put(syncID string, entry pendingSync) (supersededIDs []string) {
	pending.lock.Lock()
	defer pending.lock.Unlock()
	for heldID, held := range pending.byID {
		if held.machineID == entry.machineID && held.harnessKey == entry.harnessKey {
			supersededIDs = append(supersededIDs, heldID)
			delete(pending.byID, heldID)
		}
	}
	pending.byID[syncID] = entry
	return supersededIDs
}

func (pending *pendingSyncs) of(syncID string, machineID int) (pendingSync, bool) {
	pending.lock.Lock()
	defer pending.lock.Unlock()
	entry, held := pending.byID[syncID]
	if !held || entry.machineID != machineID {
		return pendingSync{}, false
	}
	return entry, true
}

func (pending *pendingSyncs) settle(syncID string, machineID int) (pendingSync, bool) {
	pending.lock.Lock()
	defer pending.lock.Unlock()
	entry, held := pending.byID[syncID]
	if !held || entry.machineID != machineID {
		return pendingSync{}, false
	}
	delete(pending.byID, syncID)
	return entry, true
}

func (pending *pendingSyncs) forgetSentOver(connection *outposthub.Connection) {
	pending.lock.Lock()
	defer pending.lock.Unlock()
	for heldID, held := range pending.byID {
		if held.connection == connection {
			delete(pending.byID, heldID)
		}
	}
}
