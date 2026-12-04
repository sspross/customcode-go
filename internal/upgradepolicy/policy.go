package upgradepolicy

import (
	"context"
	"log/slog"
	"maps"
	"sync"

	"github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/terminalsocket"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
)

type upgrades struct {
	hub       *outposthub.Hub
	terminals *terminal.Registry

	lock      sync.Mutex
	offeredTo map[int]*outposthub.Connection
	failed    map[int]string
	shown     map[int]wire.UpgradeFailed
}

func targetFor(build outposthub.OutpostBuild) (target wire.Upgrade, served bool) {
	offered, served := outpostdist.ForPlatform(build.OS, build.Arch)
	if !served {
		return wire.Upgrade{}, false
	}
	return wire.Upgrade{URL: outpostdist.BuildPath(build.OS, build.Arch), SHA256: offered.SHA256, Version: version.Version}, true
}

func isOlderThanTheServer(build outposthub.OutpostBuild) bool {
	order, comparable := version.Compare(build.Version, version.Version)
	return comparable && order < 0
}

func (u *upgrades) runningTerminals(machineID int) int {
	return terminalsocket.RunningTerminals(u.hub, u.terminals, machineID)
}

func (u *upgrades) claimTheOffer(connection *outposthub.Connection, target wire.Upgrade) (claimed bool) {
	u.lock.Lock()
	defer u.lock.Unlock()
	if u.offeredTo[connection.MachineID()] == connection || u.failed[connection.MachineID()] == target.SHA256 {
		return false
	}
	u.offeredTo[connection.MachineID()] = connection
	return true
}

func (u *upgrades) forget(connection *outposthub.Connection) {
	u.lock.Lock()
	defer u.lock.Unlock()
	if u.offeredTo[connection.MachineID()] == connection {
		delete(u.offeredTo, connection.MachineID())
	}
}

func (u *upgrades) upgradeWhenIdle(connection *outposthub.Connection) {
	target, served := targetFor(connection.Outpost())
	if !served || !isOlderThanTheServer(connection.Outpost()) || u.runningTerminals(connection.MachineID()) > 0 {
		return
	}
	if u.claimTheOffer(connection, target) {
		_ = connection.Send(target)
	}
}

func (u *upgrades) upgradeMachineWhenIdle(machineID int) {
	if connection, connected := u.hub.Connection(machineID); connected {
		u.upgradeWhenIdle(connection)
	}
}

func (u *upgrades) watchTerminals() {
	terminalsocket.OnTerminalReleased(u.hub, u.upgradeMachineWhenIdle)
}

func (u *upgrades) rememberFailure(ctx context.Context, connection *outposthub.Connection, report wire.UpgradeFailed) error {
	slog.WarnContext(ctx, "outpost did not move to the offered build",
		"machine_id", connection.MachineID(), "version", report.Version, "sha256", report.SHA256, "error", report.Error)
	u.lock.Lock()
	defer u.lock.Unlock()
	u.failed[connection.MachineID()] = report.SHA256
	u.shown[connection.MachineID()] = report
	return nil
}

func (u *upgrades) stopShowingTheFailure(machineID int) {
	u.lock.Lock()
	defer u.lock.Unlock()
	delete(u.shown, machineID)
}

func (u *upgrades) stopShowingTheFailureOfACurrentOutpost(connection *outposthub.Connection) {
	if !isOlderThanTheServer(connection.Outpost()) {
		u.stopShowingTheFailure(connection.MachineID())
	}
}

func (u *upgrades) shownFailures() map[int]wire.UpgradeFailed {
	u.lock.Lock()
	defer u.lock.Unlock()
	return maps.Clone(u.shown)
}
