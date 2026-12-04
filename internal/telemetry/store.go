package telemetry

import (
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

type snapshot struct {
	agent     string
	telemetry api.TelemetryOut
}

type snapshots struct {
	lock       sync.Mutex
	ofTerminal map[int]snapshot
	now        func() time.Time
}

var (
	snapshotsLock    sync.Mutex
	snapshotsByIndex = map[*terminaltoken.Index]*snapshots{}
)

func snapshotsOf(tokens *terminaltoken.Index) *snapshots {
	snapshotsLock.Lock()
	defer snapshotsLock.Unlock()
	if live, known := snapshotsByIndex[tokens]; known {
		return live
	}
	live := &snapshots{ofTerminal: map[int]snapshot{}, now: time.Now}
	snapshotsByIndex[tokens] = live
	if tokens != nil {
		tokens.OnReset(live.drop)
	}
	return live
}

func (live *snapshots) record(terminalID int, agent string, telemetry api.TelemetryOut) {
	live.lock.Lock()
	defer live.lock.Unlock()
	telemetry.LastSeenAt = live.now().UTC()
	live.ofTerminal[terminalID] = snapshot{agent: agent, telemetry: telemetry}
}

func (live *snapshots) drop(terminalID int) {
	live.lock.Lock()
	defer live.lock.Unlock()
	delete(live.ofTerminal, terminalID)
}

func (live *snapshots) all() map[int]snapshot {
	live.lock.Lock()
	defer live.lock.Unlock()
	copied := make(map[int]snapshot, len(live.ofTerminal))
	for terminalID, held := range live.ofTerminal {
		copied[terminalID] = held
	}
	return copied
}
