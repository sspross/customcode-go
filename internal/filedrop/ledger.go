package filedrop

import (
	"os"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/droplimit"
	"github.com/sspross/customcode-go/internal/outposthub"
)

const (
	statePending = "pending"
	stateLanded  = "landed"
	stateFailed  = "failed"
)

var now = time.Now

type entry struct {
	state      string
	machineID  int
	terminalID int
	updatedAt  time.Time
	path       string
	failure    string
	spoolPath  string
}

type ledger struct {
	lock    sync.Mutex
	entries map[string]*entry
}

var (
	ledgersLock  sync.Mutex
	ledgersByHub = map[*outposthub.Hub]*ledger{}
)

func ledgerOf(hub *outposthub.Hub) *ledger {
	ledgersLock.Lock()
	defer ledgersLock.Unlock()
	if held, known := ledgersByHub[hub]; known {
		return held
	}
	held := &ledger{entries: map[string]*entry{}}
	ledgersByHub[hub] = held
	return held
}

func (held *ledger) begin(dropID string, machineID, terminalID int, spoolPath string) {
	held.lock.Lock()
	defer held.lock.Unlock()
	held.pruneLocked()
	held.entries[dropID] = &entry{
		state: statePending, machineID: machineID, terminalID: terminalID, updatedAt: now(), spoolPath: spoolPath,
	}
}

func (held *ledger) forget(dropID string) {
	held.lock.Lock()
	defer held.lock.Unlock()
	if dropped, known := held.entries[dropID]; known {
		dropped.removeSpool()
		delete(held.entries, dropID)
	}
}

func (held *ledger) openPayloadOnce(dropID string, machineID int) (payload *os.File, opened bool) {
	held.lock.Lock()
	defer held.lock.Unlock()
	dropped, known := held.entries[dropID]
	if !known || dropped.machineID != machineID || dropped.spoolPath == "" {
		return nil, false
	}
	spoolPath := dropped.spoolPath
	dropped.spoolPath = ""
	payload, err := os.Open(spoolPath) //nolint:gosec // the path is the server's own spool file
	_ = os.Remove(spoolPath)
	if err != nil {
		return nil, false
	}
	return payload, true
}

func (held *ledger) settle(dropID string, machineID int, landedPath, failure string) (settled entry, accepted bool) {
	held.lock.Lock()
	defer held.lock.Unlock()
	dropped, known := held.entries[dropID]
	if !known || dropped.machineID != machineID || dropped.state != statePending {
		return entry{}, false
	}
	dropped.removeSpool()
	dropped.updatedAt = now()
	if failure != "" {
		dropped.state = stateFailed
		dropped.failure = failure
	} else {
		dropped.state = stateLanded
		dropped.path = landedPath
	}
	return *dropped, true
}

func (held *ledger) listed() map[string]entry {
	held.lock.Lock()
	defer held.lock.Unlock()
	held.pruneLocked()
	listed := make(map[string]entry, len(held.entries))
	for dropID, dropped := range held.entries {
		listed[dropID] = *dropped
	}
	return listed
}

func (held *ledger) pruneLocked() {
	current := now()
	for dropID, dropped := range held.entries {
		keptSeconds := droplimit.SettledTTLSeconds
		if dropped.state == statePending {
			keptSeconds = droplimit.PendingTTLSeconds
		}
		if current.Sub(dropped.updatedAt) > time.Duration(keptSeconds)*time.Second {
			dropped.removeSpool()
			delete(held.entries, dropID)
		}
	}
}

func (dropped *entry) removeSpool() {
	if dropped.spoolPath != "" {
		_ = os.Remove(dropped.spoolPath)
		dropped.spoolPath = ""
	}
}
