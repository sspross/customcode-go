package upgradepolicy

import (
	"context"
	"maps"
	"strconv"
	"sync"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
)

type shownFailures struct {
	lock      sync.Mutex
	ofMachine map[int]wire.UpgradeFailed
}

var (
	shownFailuresLock  sync.Mutex
	shownFailuresByHub = map[*outposthub.Hub]*shownFailures{}
)

func shownFailuresOf(hub *outposthub.Hub) *shownFailures {
	shownFailuresLock.Lock()
	defer shownFailuresLock.Unlock()
	if shown, known := shownFailuresByHub[hub]; known {
		return shown
	}
	shown := &shownFailures{ofMachine: map[int]wire.UpgradeFailed{}}
	shownFailuresByHub[hub] = shown
	return shown
}

func (shown *shownFailures) show(machineID int, report wire.UpgradeFailed) {
	shown.lock.Lock()
	defer shown.lock.Unlock()
	shown.ofMachine[machineID] = report
}

func (shown *shownFailures) forget(machineID int) {
	shown.lock.Lock()
	defer shown.lock.Unlock()
	delete(shown.ofMachine, machineID)
}

func (shown *shownFailures) all() map[int]wire.UpgradeFailed {
	shown.lock.Lock()
	defer shown.lock.Unlock()
	return maps.Clone(shown.ofMachine)
}

func init() {
	statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		shown := shownFailuresOf(dependencies.Hub)
		return func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			for machineID, report := range shown.all() {
				status.OutpostUpgradeFailures[strconv.Itoa(machineID)] = api.OutpostUpgradeFailureOut{Version: report.Version, Error: report.Error}
			}
			return nil
		}
	})
}
