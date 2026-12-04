package terminalsocket_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
)

func (s stack) presence() []int {
	s.t.Helper()
	answer := s.server.Get("/api/status", s.cookies...)
	apitest.AssertFitsDocument(s.t, "GET", "/api/status", answer)
	var status struct {
		Projects []int `json:"projects"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return status.Projects
}

func (s stack) waitForPresence(want ...int) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	var got []int
	for time.Now().Before(deadline) {
		got = s.presence()
		if slices.Equal(got, want) {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("presence = %v; want %v", got, want)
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

	stack.remove(fmt.Sprintf("/api/terminals/%d", place.terminalID))
	stack.waitForPresence()
}
