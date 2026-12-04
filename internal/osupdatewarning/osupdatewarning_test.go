package osupdatewarning_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/osupdatewarning"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	waitSeconds      = 5
	pollMilliseconds = 5
	noWarning        = "{}"
)

type stack struct {
	t        *testing.T
	server   apitest.Server
	cookies  []*http.Cookie
	endpoint string
}

func newStack(t *testing.T) stack {
	t.Helper()
	server := apitest.NewServer(t)
	return stack{t: t, server: server, cookies: server.LogIn(t), endpoint: fakeoutpost.Listen(t, server)}
}

func (s stack) warnings() string {
	s.t.Helper()
	answer := s.server.Get("/api/status", s.cookies...)
	apitest.AssertFitsDocument(s.t, "GET", "/api/status", answer)
	var status struct {
		OSUpdates json.RawMessage `json:"os_updates"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return string(status.OSUpdates)
}

func (s stack) waitUntilWarnings(want string) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		got = s.warnings()
		if got == want {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("the status poll warns %s; want %s", got, want)
}

func TestPendingUpdatesOrANeededRebootWarnWithTheirFacts(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	vm := fakeoutpost.Enroll(t, stack.server, stack.cookies, "vm")
	if got := stack.warnings(); got != noWarning {
		t.Fatalf("before any report the status poll warns %s; want %s", got, noWarning)
	}

	fakeoutpost.Connect(t, stack.endpoint, laptop).Send(wire.OSUpdates{PendingCount: 12, RebootRequiredPackages: []string{}})
	fakeoutpost.Connect(t, stack.endpoint, vm).Send(wire.OSUpdates{RebootRequired: true, RebootRequiredPackages: []string{"libc6"}})

	stack.waitUntilWarnings(fmt.Sprintf(
		`{"%d":{"pending_count":12,"reboot_required":false,"reboot_required_packages":[]},`+
			`"%d":{"pending_count":0,"reboot_required":true,"reboot_required_packages":["libc6"]}}`, laptop.ID, vm.ID))
}

func TestAReportWithNothingPendingAndNoRebootIsNoEntry(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)

	outpost.Send(wire.OSUpdates{PendingCount: 3})
	stack.waitUntilWarnings(fmt.Sprintf(`{"%d":{"pending_count":3,"reboot_required":false,"reboot_required_packages":[]}}`, laptop.ID))

	outpost.Send(wire.OSUpdates{RebootRequiredPackages: []string{}})
	stack.waitUntilWarnings(noWarning)
}

func TestAMachineThatReportsNothingHasNoEntry(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")

	fakeoutpost.Connect(t, stack.endpoint, laptop)

	if got := stack.warnings(); got != noWarning {
		t.Fatalf("a connected Machine without a report warns %s; want %s", got, noWarning)
	}
}

func TestADisconnectRemovesTheEntryAndAReconnectStartsWithout(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
	outpost.Send(wire.OSUpdates{PendingCount: 3, RebootRequired: true})
	stack.waitUntilWarnings(fmt.Sprintf(`{"%d":{"pending_count":3,"reboot_required":true,"reboot_required_packages":[]}}`, laptop.ID))

	outpost.Disconnect()
	stack.waitUntilWarnings(noWarning)

	fakeoutpost.Connect(t, stack.endpoint, laptop)
	if got := stack.warnings(); got != noWarning {
		t.Fatalf("after a reconnect without a report the status poll warns %s; want %s", got, noWarning)
	}
}
