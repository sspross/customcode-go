package agentstatus_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	_ "github.com/sspross/customcode-go/internal/agentstatus"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	waitSeconds      = 5
	pollMilliseconds = 5
	nothingShown     = "terminals map[] projects map[]"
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

func (s stack) restarted() stack {
	s.t.Helper()
	handler, err := httpserver.NewHandler(httpserver.Dependencies{
		Store: s.server.Store, URL: apitest.ServerURL, Config: s.server.Config,
	})
	if err != nil {
		s.t.Fatalf("build the handler of the restarted server: %v", err)
	}
	server := apitest.Server{Store: s.server.Store, Config: s.server.Config, Handler: handler}
	return stack{t: s.t, server: server, cookies: s.cookies, endpoint: fakeoutpost.Listen(s.t, server)}
}

func (s stack) post(wantStatus int, path string, body, into any) {
	s.t.Helper()
	encoded := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		encoded = string(raw)
	}
	answer := s.server.Send(http.MethodPost, path, encoded, s.cookies...)
	if answer.Status != wantStatus {
		s.t.Fatalf("POST %s %s: status = %d, body = %s; want %d", path, encoded, answer.Status, answer.Body, wantStatus)
	}
	if err := json.Unmarshal([]byte(answer.Body), into); err != nil {
		s.t.Fatalf("POST %s answered %s: %v", path, answer.Body, err)
	}
}

func (s stack) remove(path string) {
	s.t.Helper()
	answer := s.server.Send(http.MethodDelete, path, "", s.cookies...)
	if answer.Status != http.StatusNoContent {
		s.t.Fatalf("DELETE %s: status = %d, body = %s; want 204", path, answer.Status, answer.Body)
	}
}

type project struct {
	id        int
	sessionID int
}

func (s stack) projectOn(machine fakeoutpost.Machine, name string) project {
	s.t.Helper()
	var created struct {
		ID int `json:"id"`
	}
	s.post(http.StatusCreated, "/api/projects", map[string]any{"name": name, "machine_id": machine.ID, "remote_dir": "~/" + name}, &created)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", created.ID), nil, &opened)
	return project{id: created.ID, sessionID: opened.SessionID}
}

func (s stack) terminalIn(place project) uint32 {
	s.t.Helper()
	var terminal struct {
		ID uint32 `json:"id"`
	}
	s.post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", place.sessionID), nil, &terminal)
	return terminal.ID
}

func (s stack) shown() string {
	s.t.Helper()
	answer := s.server.Get("/api/status", s.cookies...)
	apitest.AssertFitsDocument(s.t, "GET", "/api/status", answer)
	var status struct {
		Terminals map[string]string `json:"terminal_agent_states"`
		Projects  map[string]string `json:"project_agent_states"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatalf("GET /api/status answered %s: %v", answer.Body, err)
	}
	return fmt.Sprintf("terminals %v projects %v", status.Terminals, status.Projects)
}

func (s stack) waitUntilShown(want string) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	got := ""
	for time.Now().Before(deadline) {
		got = s.shown()
		if got == want {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("the status poll shows %s; want %s", got, want)
}

func (s stack) waitUntilItsPongWasHandled(machine fakeoutpost.Machine, outpost *fakeoutpost.Outpost) {
	s.t.Helper()
	outpost.Send(wire.Pong{TS: json.RawMessage("1")})
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		var machines []struct {
			ID    int      `json:"id"`
			RTTMs *float64 `json:"rtt_ms"`
		}
		answer := s.server.Get("/api/machines", s.cookies...)
		if err := json.Unmarshal([]byte(answer.Body), &machines); err != nil {
			s.t.Fatalf("GET /api/machines answered %s: %v", answer.Body, err)
		}
		for _, listed := range machines {
			if listed.ID == machine.ID && listed.RTTMs != nil {
				return
			}
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("timed out waiting until the pong of machine %d was handled", machine.ID)
}

func TestAReportedStateShowsOnItsTerminalAndRollsUpToItsProject(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	website := stack.projectOn(laptop, "website")
	shop := stack.projectOn(laptop, "shop")
	first, second, third := stack.terminalIn(website), stack.terminalIn(website), stack.terminalIn(shop)
	plainShell := stack.terminalIn(shop)
	if got := stack.shown(); got != nothingShown {
		t.Fatalf("before any report the status poll shows %s; want %s", got, nothingShown)
	}

	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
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
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	vm := fakeoutpost.Enroll(t, stack.server, stack.cookies, "vm")
	website := stack.projectOn(laptop, "website")
	shop := stack.projectOn(vm, "shop")
	first, second, onTheVM := stack.terminalIn(website), stack.terminalIn(website), stack.terminalIn(shop)

	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
	other := fakeoutpost.Connect(t, stack.endpoint, vm)
	outpost.Send(wire.AgentState{TerminalID: first, State: "working"})
	outpost.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	other.Send(wire.AgentState{TerminalID: onTheVM, State: "idle"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:blocked %d:idle] projects map[%d:blocked %d:idle]",
		first, second, onTheVM, website.id, shop.id))

	outpost.Disconnect()
	onlyTheVM := fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", onTheVM, shop.id)
	stack.waitUntilShown(onlyTheVM)

	back := fakeoutpost.Connect(t, stack.endpoint, laptop)
	stack.waitUntilItsPongWasHandled(laptop, back)
	if got := stack.shown(); got != onlyTheVM {
		t.Fatalf("after a reconnect without a re-report the status poll shows %s; want %s", got, onlyTheVM)
	}
	back.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:blocked %d:idle] projects map[%d:blocked %d:idle]",
		second, onTheVM, website.id, shop.id))
}

func TestAConnectionThatSupersedesAnotherStartsWithoutTheStatesOfTheOldOne(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)

	old := fakeoutpost.Connect(t, stack.endpoint, laptop)
	old.Send(wire.AgentState{TerminalID: first, State: "working"})
	old.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:working %d:blocked] projects map[%d:blocked]", first, second, website.id))

	superseding := fakeoutpost.Connect(t, stack.endpoint, laptop)
	superseding.Send(wire.AgentState{TerminalID: first, State: "idle"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:idle] projects map[%d:idle]", first, website.id))
}

func TestARestartedServerStartsEmpty(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	website := stack.projectOn(laptop, "website")
	terminalID := stack.terminalIn(website)
	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
	outpost.Send(wire.AgentState{TerminalID: terminalID, State: "working"})
	working := fmt.Sprintf("terminals map[%d:working] projects map[%d:working]", terminalID, website.id)
	stack.waitUntilShown(working)

	restarted := stack.restarted()
	if got := restarted.shown(); got != nothingShown {
		t.Fatalf("a restarted server shows %s; want %s", got, nothingShown)
	}
	back := fakeoutpost.Connect(t, restarted.endpoint, laptop)
	back.Send(wire.AgentState{TerminalID: terminalID, State: "working"})
	restarted.waitUntilShown(working)
}

func TestAnUnknownStateValueFromTheWireIsIgnored(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)
	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
	outpost.Send(wire.AgentState{TerminalID: first, State: "working"})
	working := fmt.Sprintf("terminals map[%d:working] projects map[%d:working]", first, website.id)
	stack.waitUntilShown(working)

	for _, unknown := range []string{"thinking", "", "Working", "done", "clear"} {
		outpost.Send(wire.AgentState{TerminalID: first, State: unknown})
		outpost.Send(wire.AgentState{TerminalID: second, State: unknown})
	}
	stack.waitUntilItsPongWasHandled(laptop, outpost)
	if got := stack.shown(); got != working {
		t.Fatalf("after unknown state values the status poll shows %s; want %s", got, working)
	}
}

func TestADeletedTerminalNoLongerShowsItsState(t *testing.T) {
	stack := newStack(t)
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	website := stack.projectOn(laptop, "website")
	first, second := stack.terminalIn(website), stack.terminalIn(website)
	outpost := fakeoutpost.Connect(t, stack.endpoint, laptop)
	outpost.Send(wire.AgentState{TerminalID: first, State: "idle"})
	outpost.Send(wire.AgentState{TerminalID: second, State: "blocked"})
	stack.waitUntilShown(fmt.Sprintf("terminals map[%d:idle %d:blocked] projects map[%d:blocked]", first, second, website.id))

	stack.remove(fmt.Sprintf("/api/terminals/%d", second))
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
	laptop := fakeoutpost.Enroll(t, stack.server, stack.cookies, "laptop")
	vm := fakeoutpost.Enroll(t, stack.server, stack.cookies, "vm")
	website := stack.projectOn(laptop, "website")
	terminalID := stack.terminalIn(website)
	fakeoutpost.Connect(t, stack.endpoint, laptop)
	stranger := fakeoutpost.Connect(t, stack.endpoint, vm)
	stranger.Send(wire.AgentState{TerminalID: terminalID, State: "blocked"})
	stack.waitUntilItsPongWasHandled(vm, stranger)
	if got := stack.shown(); got != nothingShown {
		t.Fatalf("after a report for another Machine's terminal the status poll shows %s; want %s", got, nothingShown)
	}
}
