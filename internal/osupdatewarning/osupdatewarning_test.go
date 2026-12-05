package osupdatewarning_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/osupdatewarning"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	noWarning = "{}"
)

type stack struct {
	fakeoutpost.Stack
}

func newStack(t *testing.T) stack {
	t.Helper()
	return stack{fakeoutpost.NewStack(t)}
}

func (s stack) warnings() string {
	s.T.Helper()
	var status struct {
		OSUpdates json.RawMessage `json:"os_updates"`
	}
	s.Status(&status)
	return string(status.OSUpdates)
}

func (s stack) waitUntilWarnings(want string) {
	s.T.Helper()
	waittest.UntilEqual(s.T, "the status poll's warnings", want, s.warnings)
}

func TestPendingUpdatesOrANeededRebootWarnWithTheirFacts(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	vm := stack.Enroll("vm")
	if got := stack.warnings(); got != noWarning {
		t.Fatalf("before any report the status poll warns %s; want %s", got, noWarning)
	}

	stack.Connect(laptop).Send(wire.OSUpdates{PendingCount: 12, RebootRequiredPackages: []string{}})
	stack.Connect(vm).Send(wire.OSUpdates{RebootRequired: true, RebootRequiredPackages: []string{"libc6"}})

	stack.waitUntilWarnings(fmt.Sprintf(
		`{"%d":{"pending_count":12,"reboot_required":false,"reboot_required_packages":[]},`+
			`"%d":{"pending_count":0,"reboot_required":true,"reboot_required_packages":["libc6"]}}`, laptop.ID, vm.ID))
}

func TestAReportWithNothingPendingAndNoRebootIsNoEntry(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	outpost := stack.Connect(laptop)

	outpost.Send(wire.OSUpdates{PendingCount: 3})
	stack.waitUntilWarnings(fmt.Sprintf(`{"%d":{"pending_count":3,"reboot_required":false,"reboot_required_packages":[]}}`, laptop.ID))

	outpost.Send(wire.OSUpdates{RebootRequiredPackages: []string{}})
	stack.waitUntilWarnings(noWarning)
}

func TestAMachineThatReportsNothingHasNoEntry(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")

	stack.Connect(laptop)

	if got := stack.warnings(); got != noWarning {
		t.Fatalf("a connected Machine without a report warns %s; want %s", got, noWarning)
	}
}

func TestADisconnectRemovesTheEntryAndAReconnectStartsWithout(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	outpost := stack.Connect(laptop)
	outpost.Send(wire.OSUpdates{PendingCount: 3, RebootRequired: true})
	stack.waitUntilWarnings(fmt.Sprintf(`{"%d":{"pending_count":3,"reboot_required":true,"reboot_required_packages":[]}}`, laptop.ID))

	outpost.Disconnect()
	stack.waitUntilWarnings(noWarning)

	stack.Connect(laptop)
	if got := stack.warnings(); got != noWarning {
		t.Fatalf("after a reconnect without a report the status poll warns %s; want %s", got, noWarning)
	}
}
