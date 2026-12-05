package terminalsocket_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
)

func (s stack) presence() []int {
	s.T.Helper()
	answer := s.Server.Get("/api/status", s.Cookies...)
	apitest.AssertFitsDocument(s.T, "GET", "/api/status", answer)
	var status struct {
		Projects []int `json:"projects"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.T.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return status.Projects
}

func (s stack) waitForPresence(want ...int) {
	s.T.Helper()
	var got []int
	reached := waittest.HoldsWithin(waittest.DefaultWait, func() bool {
		got = s.presence()
		return slices.Equal(got, want)
	})
	if !reached {
		s.T.Fatalf("presence = %v; want %v", got, want)
	}
}

func TestPresenceFollowsSpawnExitDisconnectAndReattach(t *testing.T) {
	stack := newStack(t)
	later := stack.workplaceIn("vm", websiteDirectory)
	place := stack.workplace()
	if got := fmt.Sprint(stack.presence()); got != "[]" {
		t.Fatalf("presence before any shell = %s; want []", got)
	}

	outpost, viewer := stack.started(place)
	other, _ := stack.started(later)
	stack.waitForPresence(later.projectID, place.projectID)

	exitCode := 0
	other.Send(wire.Exit{TerminalID: uint32(later.terminalID), ExitCode: &exitCode})
	stack.waitForPresence(place.projectID)

	viewer.close()
	stack.waitForPresence(place.projectID)

	outpost.Disconnect()
	stack.waitForPresence()

	stack.reconnect(place.machine, wire.HelloTerminal{TerminalID: uint32(place.terminalID), Alive: true})
	stack.waitForPresence(place.projectID)

	stack.Delete(fmt.Sprintf("/api/terminals/%d", place.terminalID))
	stack.waitForPresence()
}
