package parcel

import (
	"os"
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/terminaltoken"
)

var now = time.Now

type entry struct {
	parcelID   string
	filename   string
	sizeBytes  int64
	projectID  int
	terminalID int
	createdAt  time.Time
	arrival    uint64
	spoolPath  string
}

type ledger struct {
	lock     sync.Mutex
	entries  map[string]*entry
	arrivals uint64
}

var (
	ledgersLock    sync.Mutex
	ledgersByIndex = map[*terminaltoken.Index]*ledger{}
)

func ledgerOf(tokens *terminaltoken.Index) *ledger {
	ledgersLock.Lock()
	defer ledgersLock.Unlock()
	if held, known := ledgersByIndex[tokens]; known {
		return held
	}
	held := &ledger{entries: map[string]*entry{}}
	ledgersByIndex[tokens] = held
	return held
}

func (held *ledger) register(received entry) {
	held.lock.Lock()
	defer held.lock.Unlock()
	held.pruneLocked()
	held.arrivals++
	received.createdAt = now()
	received.arrival = held.arrivals
	held.entries[received.parcelID] = &received
	for len(held.entries) > MaxPendingCount {
		held.removeLocked(held.oldestLocked())
	}
}

func (held *ledger) forget(parcelID string) {
	held.lock.Lock()
	defer held.lock.Unlock()
	if parcel, known := held.entries[parcelID]; known {
		held.removeLocked(parcel)
	}
}

func (held *ledger) open(parcelID string) (parcel entry, payload *os.File, found bool) {
	held.lock.Lock()
	defer held.lock.Unlock()
	held.pruneLocked()
	known, listed := held.entries[parcelID]
	if !listed {
		return entry{}, nil, false
	}
	payload, err := os.Open(known.spoolPath)
	if err != nil {
		return entry{}, nil, false
	}
	return *known, payload, true
}

func (held *ledger) listed() []entry {
	held.lock.Lock()
	defer held.lock.Unlock()
	held.pruneLocked()
	listed := make([]entry, 0, len(held.entries))
	for _, parcel := range held.entries {
		listed = append(listed, *parcel)
	}
	return listed
}

func (held *ledger) pruneLocked() {
	current := now()
	for _, parcel := range held.entries {
		if current.Sub(parcel.createdAt) > TTLSeconds*time.Second {
			held.removeLocked(parcel)
		}
	}
}

func (held *ledger) oldestLocked() *entry {
	var oldest *entry
	for _, parcel := range held.entries {
		if oldest == nil || parcel.arrival < oldest.arrival {
			oldest = parcel
		}
	}
	return oldest
}

func (held *ledger) removeLocked(parcel *entry) {
	_ = os.Remove(parcel.spoolPath)
	delete(held.entries, parcel.parcelID)
}
