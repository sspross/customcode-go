package editortunnel

import (
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

type liveTunnels struct {
	hub         *outposthub.Hub
	lock        sync.Mutex
	lastReport  map[int]api.EditorTunnelReportOut
	settledOver map[int]*outposthub.Connection
}

var (
	liveLock  sync.Mutex
	liveByHub = map[*outposthub.Hub]*liveTunnels{}
)

func liveOf(hub *outposthub.Hub) *liveTunnels {
	liveLock.Lock()
	defer liveLock.Unlock()
	if live, known := liveByHub[hub]; known {
		return live
	}
	live := &liveTunnels{hub: hub, lastReport: map[int]api.EditorTunnelReportOut{}, settledOver: map[int]*outposthub.Connection{}}
	liveByHub[hub] = live
	return live
}

func (live *liveTunnels) keep(connection *outposthub.Connection, status wire.EditorTunnelStatus, reportedAt time.Time) (isFirstOfItsConnection bool) {
	live.lock.Lock()
	defer live.lock.Unlock()
	machineID := connection.MachineID()
	live.lastReport[machineID] = api.EditorTunnelReportOut{
		State:           status.State,
		DeviceCode:      status.DeviceCode,
		VerificationURL: status.VerificationURL,
		Error:           status.Error,
		ReportedAt:      reportedAt,
	}
	if live.settledOver[machineID] == connection {
		return false
	}
	live.settledOver[machineID] = connection
	return true
}

func (live *liveTunnels) reportOf(machineID int) *api.EditorTunnelReportOut {
	live.lock.Lock()
	defer live.lock.Unlock()
	report, reported := live.lastReport[machineID]
	if !reported {
		return nil
	}
	return &report
}

func (live *liveTunnels) reportsATunnel(machineID int) bool {
	report := live.reportOf(machineID)
	return report != nil && report.State != wire.EditorTunnelOff
}

func (live *liveTunnels) theUserDecidedOver(connection *outposthub.Connection) {
	live.lock.Lock()
	defer live.lock.Unlock()
	live.settledOver[connection.MachineID()] = connection
}

func (live *liveTunnels) forgetReportOf(machineID int) {
	live.lock.Lock()
	defer live.lock.Unlock()
	delete(live.lastReport, machineID)
}
