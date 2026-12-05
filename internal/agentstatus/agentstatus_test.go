package agentstatus_test

import (
	"fmt"
	"net/http"
	"testing"

	_ "github.com/sspross/customcode-go/internal/agentstatus"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	nothingShown = "terminals map[] projects map[]"
)

type stack struct {
	fakeoutpost.Stack
}

func newStack(t *testing.T) stack {
	t.Helper()
	return stack{fakeoutpost.NewStack(t)}
}

func (s stack) restarted() stack {
	s.T.Helper()
	handler, err := httpserver.NewHandler(httpserver.Dependencies{
		Store: s.Server.Store, URL: apitest.ServerURL, Config: s.Server.Config,
	})
	if err != nil {
		s.T.Fatalf("build the handler of the restarted server: %v", err)
	}
	return stack{s.RestartedAs(apitest.Server{Store: s.Server.Store, Config: s.Server.Config, Handler: handler})}
}

type project struct {
	id        int
	sessionID int
}

func (s stack) projectOn(machine fakeoutpost.Machine, name string) project {
	s.T.Helper()
	var created struct {
		ID int `json:"id"`
	}
	s.PostJSON(http.StatusCreated, "/api/projects", map[string]any{"name": name, "machine_id": machine.ID, "remote_dir": "~/" + name}, &created)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.PostJSON(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", created.ID), nil, &opened)
	return project{id: created.ID, sessionID: opened.SessionID}
}

func (s stack) terminalIn(place project) uint32 {
	s.T.Helper()
	var terminal struct {
		ID uint32 `json:"id"`
	}
	s.PostJSON(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", place.sessionID), nil, &terminal)
	return terminal.ID
}

func (s stack) shown() string {
	s.T.Helper()
	var status struct {
		Terminals map[string]string `json:"terminal_agent_states"`
		Projects  map[string]string `json:"project_agent_states"`
	}
	s.Status(&status)
	return fmt.Sprintf("terminals %v projects %v", status.Terminals, status.Projects)
}

func (s stack) waitUntilShown(want string) {
	s.T.Helper()
	waittest.UntilEqual(s.T, "the status poll", want, s.shown)
}

func TestAReportedStateShowsOnItsTerminalAndRollsUpToItsProject(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	website := stack.projectOn(laptop, "website")
	shop := stack.projectOn(laptop, "shop")
	first, second, third := stack.terminalIn(website), stack.terminalIn(website), stack.terminalIn(shop)
	plainShell := stack.terminalIn(shop)
	if got := stack.shown(); got != nothingShown {
		t.Fatalf("before any report the status poll shows %s; want %s", got, nothingShown)
	}

	outpost := stack.Connect(laptop)
	outpost.Send(wire.AgentState{TerminalID: first, State: "working"})
	outpost.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	outpost.Send(wire.AgentState{TerminalID: third, State: "idle"})
	outpost.Send(wire.AgentState{TerminalID: plainShell, State: "none"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:blocked %d:idle] projects map[%d:blocked %d:idle]",
		first, second, third, website.id, shop.id))

	outpost.Send(wire.AgentState{TerminalID: second, State: "idle"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:idle %d:idle] projects map[%d:working %d:idle]",
		first, second, third, website.id, shop.id))

	outpost.Send(wire.AgentState{TerminalID: third, State: "none"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:idle] projects map[%d:working]", first, second, website.id))
}

func TestADisconnectClearsEveryStateOfThatMachineAndAReReportRestoresThem(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	vm := stack.Enroll("vm")
	website := stack.projectOn(laptop, "website")
	shop := stack.projectOn(vm, "shop")
	first, second, onTheVM := stack.terminalIn(website), stack.terminalIn(website), stack.terminalIn(shop)

	outpost := stack.Connect(laptop)
	other := stack.Connect(vm)
	outpost.Send(wire.AgentState{TerminalID: first, State: "working"})
	outpost.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	other.Send(wire.AgentState{TerminalID: onTheVM, State: "idle"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:blocked %d:idle] projects map[%d:blocked %d:idle]",
		first, second, onTheVM, website.id, shop.id))

	outpost.Disconnect()
	onlyTheVM := fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", onTheVM, shop.id)
	stack.waitUntilShown(onlyTheVM)

	back := stack.Connect(laptop)
	stack.WaitUntilItsPongWasHandled(laptop, back)
	if got := stack.shown(); got != onlyTheVM {
		t.Fatalf("after a reconnect without a re-report the status poll shows %s; want %s", got, onlyTheVM)
	}
	back.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:blocked %d:idle] projects map[%d:blocked %d:idle]",
		second, onTheVM, website.id, shop.id))
}

func TestAConnectionThatSupersedesAnotherStartsWithoutTheStatesOfTheOldOne(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)

	old := stack.Connect(laptop)
	old.Send(wire.AgentState{TerminalID: first, State: "working"})
	old.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:blocked] projects map[%d:blocked]", first, second, website.id))

	superseding := stack.Connect(laptop)
	superseding.Send(wire.AgentState{TerminalID: first, State: "idle"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", first, website.id))
}

func TestARestartedServerStartsEmpty(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	website := stack.projectOn(laptop, "website")
	terminalID := stack.terminalIn(website)
	outpost := stack.Connect(laptop)
	outpost.Send(wire.AgentState{TerminalID: terminalID, State: "working"})
	working := fmt.Sprintf("terminals map[%d:working] projects map[%d:working]", terminalID, website.id)
	stack.waitUntilShown(working)

	restarted := stack.restarted()
	if got := restarted.shown(); got != nothingShown {
		t.Fatalf("a restarted server shows %s; want %s", got, nothingShown)
	}
	back := restarted.Connect(laptop)
	back.Send(wire.AgentState{TerminalID: terminalID, State: "working"})
	restarted.waitUntilShown(working)
}

func TestAnUnknownStateValueFromTheWireIsIgnored(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)
	outpost := stack.Connect(laptop)
	outpost.Send(wire.AgentState{TerminalID: first, State: "working"})
	working := fmt.Sprintf("terminals map[%d:working] projects map[%d:working]", first, website.id)
	stack.waitUntilShown(working)

	for _, unknown := range []string{"thinking", "", "Working", "done", "clear"} {
		outpost.Send(wire.AgentState{TerminalID: first, State: unknown})
		outpost.Send(wire.AgentState{TerminalID: second, State: unknown})
	}
	stack.WaitUntilItsPongWasHandled(laptop, outpost)
	if got := stack.shown(); got != working {
		t.Fatalf("after unknown state values the status poll shows %s; want %s", got, working)
	}
}

func TestADeletedTerminalNoLongerShowsItsState(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)
	outpost := stack.Connect(laptop)
	outpost.Send(wire.AgentState{TerminalID: first, State: "idle"})
	outpost.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:idle %d:blocked] projects map[%d:blocked]", first, second, website.id))

	stack.Delete(fmt.Sprintf("/api/terminals/%d", second))
	if got, want := stack.shown(), fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", first, website.id); got != want {
		t.Fatalf("after the delete the status poll shows %s; want %s", got, want)
	}

	recreated := stack.terminalIn(website)
	if got, want := stack.shown(), fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", first, website.id); got != want {
		t.Fatalf("with terminal %d created after the delete the status poll shows %s; want %s", recreated, got, want)
	}
}

func TestAStateForATerminalOfAnotherMachineIsNotShown(t *testing.T) {
	stack := newStack(t)
	laptop := stack.Enroll("laptop")
	vm := stack.Enroll("vm")
	website := stack.projectOn(laptop, "website")
	terminalID := stack.terminalIn(website)
	stack.Connect(laptop)
	stranger := stack.Connect(vm)
	stranger.Send(wire.AgentState{TerminalID: terminalID, State: "blocked"})
	stack.WaitUntilItsPongWasHandled(vm, stranger)
	if got := stack.shown(); got != nothingShown {
		t.Fatalf("after a report for another Machine's terminal the status poll shows %s; want %s", got, nothingShown)
	}
}
