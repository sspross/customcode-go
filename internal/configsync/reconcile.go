package configsync

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/sspross/customcode-go/internal/configpayload"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/machinestate"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const syncFailedWithoutAReason = "the sync failed on the machine"

type reconciler struct {
	hub     *outposthub.Hub
	config  *configstore.Store
	pending *pendingSyncs

	passLock sync.Mutex
}

type pass struct {
	payloads map[string]configpayload.Payload
	tars     map[string][]byte
}

func (r *reconciler) startPass(ctx context.Context) (*pass, error) {
	files, err := r.config.Files(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the config store for a reconcile: %w", err)
	}
	started := &pass{payloads: map[string]configpayload.Payload{}, tars: map[string][]byte{}}
	for _, each := range harness.All() {
		started.payloads[each.Key] = configpayload.Resolve(files, each)
	}
	return started, nil
}

func (p *pass) tarOf(owner harness.Harness) ([]byte, error) {
	if built, isBuilt := p.tars[owner.Key]; isBuilt {
		return built, nil
	}
	built, err := p.payloads[owner.Key].Tar()
	if err != nil {
		return nil, err
	}
	p.tars[owner.Key] = built
	return built, nil
}

func (r *reconciler) reconcileOnConnect(ctx context.Context, connection *outposthub.Connection, hello wire.Hello) {
	r.passLock.Lock()
	defer r.passLock.Unlock()
	started, err := r.startPass(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "reconcile on connect failed; the machine stays outdated until the next store write", "machine_id", connection.MachineID(), "error", err)
		return
	}
	r.reconcile(ctx, started, connection, machinestate.Parse(hello.Config))
}

func (r *reconciler) nudgeEveryConnectedMachine(ctx context.Context) {
	r.passLock.Lock()
	defer r.passLock.Unlock()
	started, err := r.startPass(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "reconcile after a store write failed; machines stay outdated until their next connect", "error", err)
		return
	}
	for _, connection := range r.hub.Connections() {
		r.reconcile(ctx, started, connection, workspace.ConfigStates(r.hub, connection))
	}
}

func (r *reconciler) reconcile(ctx context.Context, started *pass, connection *outposthub.Connection, reported machinestate.States) {
	outpostIsCurrent := version.Same(connection.Outpost().Version, version.Version)
	for _, each := range harness.All() {
		if !reported.NeedsSync(each, started.payloads[each.Key].Hash()) {
			continue
		}
		if !outpostIsCurrent {
			slog.InfoContext(ctx, "withholding the config payload from an outpost of another version until it is upgraded",
				"machine_id", connection.MachineID(), "outpost_version", connection.Outpost().Version)
			return
		}
		if !r.send(ctx, started, connection, each) {
			return
		}
	}
}

func (r *reconciler) send(ctx context.Context, started *pass, connection *outposthub.Connection, owner harness.Harness) (stillConnected bool) {
	tarBytes, err := started.tarOf(owner)
	if err != nil {
		slog.ErrorContext(ctx, "could not build a config payload; the machine stays outdated until its next connect",
			"harness", owner.Key, "machine_id", connection.MachineID(), "error", err)
		return true
	}
	syncID := newSyncID()
	superseded := r.pending.put(syncID, pendingSync{connection: connection, machineID: connection.MachineID(), harnessKey: owner.Key, tarBytes: tarBytes})
	for _, supersededID := range superseded {
		slog.InfoContext(ctx, "sync superseded before its result landed; its payload is no longer fetchable",
			"sync_id", supersededID, "superseded_by", syncID, "harness", owner.Key, "machine_id", connection.MachineID())
	}
	if err := connection.Send(wire.Sync{SyncID: syncID, Harness: owner.Key, URL: wire.ConfigTarPath(syncID)}); err != nil {
		r.pending.settle(syncID, connection.MachineID())
		return false
	}
	return true
}

func (r *reconciler) settle(ctx context.Context, connection *outposthub.Connection, result wire.SyncResult) error {
	settled, wasPending := r.pending.settle(result.SyncID, connection.MachineID())
	if !wasPending {
		slog.DebugContext(ctx, "ignoring the result of an unknown or foreign sync", "sync_id", result.SyncID, "machine_id", connection.MachineID())
		return nil
	}
	if !result.OK {
		reason := result.Error
		if reason == "" {
			reason = syncFailedWithoutAReason
		}
		slog.WarnContext(ctx, "sync failed on the machine", "sync_id", result.SyncID, "harness", settled.harnessKey, "machine_id", connection.MachineID(), "error", reason)
	}
	return nil
}

func (r *reconciler) forget(connection *outposthub.Connection) {
	r.pending.forgetSentOver(connection)
}
