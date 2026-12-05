package terminalsocket_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/upgradepolicy"
	"github.com/sspross/customcode-go/internal/wire"
)

type heldConnectHooks struct {
	holds   chan struct{}
	mayGoOn chan struct{}
}

func hubWithConnectHooksThatCanBeHeld(t *testing.T) (*outposthub.Hub, *heldConnectHooks) {
	t.Helper()
	held := &heldConnectHooks{holds: make(chan struct{}, 1), mayGoOn: make(chan struct{})}
	hub := outposthub.New()
	hub.OnConnect(func(context.Context, *outposthub.Connection, wire.Hello) {
		select {
		case <-held.holds:
			<-held.mayGoOn
		default:
		}
	})
	t.Cleanup(held.release)
	return hub, held
}

func (held *heldConnectHooks) holdTheNextConnect() {
	held.holds <- struct{}{}
}

func (held *heldConnectHooks) release() {
	select {
	case <-held.mayGoOn:
	default:
		close(held.mayGoOn)
	}
}

func TestAMachineStillReconnectingWithoutItsShellShowsNoPresenceAndNoRunningTerminal(t *testing.T) {
	hub, held := hubWithConnectHooksThatCanBeHeld(t)
	stack := newStackOn(t, hub)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	stack.waitForPresence(place.projectID)
	viewer.close()
	outpost.Disconnect()
	stack.waitForPresence()

	held.holdTheNextConnect()
	stack.reconnect(place.machine)

	if got := fmt.Sprint(stack.presence()); got != "[]" {
		t.Fatalf("presence while the Machine reconnects without its shell = %s; want []", got)
	}
	if got := stack.runningTerminals(place.machine); got != 0 {
		t.Fatalf("running Terminals while the Machine reconnects without its shell = %d; want 0", got)
	}
	held.release()
	stack.waitForPresence()
}

func TestAMachineStillReconnectingWithAShellTheServerDoesNotHoldShowsItsPresenceAndItsRunningTerminal(t *testing.T) {
	hub, held := hubWithConnectHooksThatCanBeHeld(t)
	stack := newStackOn(t, hub)
	place := stack.workplace()

	held.holdTheNextConnect()
	stack.reconnect(place.machine, wire.HelloTerminal{TerminalID: uint32(place.terminalID), Alive: true})

	if got, want := fmt.Sprint(stack.presence()), fmt.Sprint([]int{place.projectID}); got != want {
		t.Fatalf("presence while the Machine reconnects with a running shell = %s; want %s", got, want)
	}
	if got := stack.runningTerminals(place.machine); got != 1 {
		t.Fatalf("running Terminals while the Machine reconnects with a running shell = %d; want 1", got)
	}
	held.release()
	stack.waitForPresence(place.projectID)
}

func (s stack) runningTerminals(machine fakeoutpost.Machine) int {
	s.T.Helper()
	var preview api.OutpostUpgradeOut
	s.Send(http.StatusOK, http.MethodGet, fmt.Sprintf("/api/machines/%d/upgrade", machine.ID), "", &preview)
	return preview.RunningTerminals
}
