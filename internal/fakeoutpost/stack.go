package fakeoutpost

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
)

const statusPath = "/api/status"

type Stack struct {
	T        *testing.T
	Server   apitest.Server
	Cookies  []*http.Cookie
	Endpoint string
}

func NewStack(t *testing.T) Stack {
	t.Helper()
	return StackOver(t, apitest.NewServer(t))
}

func StackOver(t *testing.T, server apitest.Server) Stack {
	t.Helper()
	return Stack{T: t, Server: server, Cookies: server.LogIn(t), Endpoint: Listen(t, server)}
}

func (s Stack) RestartedAs(server apitest.Server) Stack {
	s.T.Helper()
	return Stack{T: s.T, Server: server, Cookies: s.Cookies, Endpoint: Listen(s.T, server)}
}

func (s Stack) Enroll(name string) Machine {
	s.T.Helper()
	return Enroll(s.T, s.Server, s.Cookies, name)
}

func (s Stack) Connect(machine Machine) *Outpost {
	s.T.Helper()
	return Connect(s.T, s.Endpoint, machine)
}

func (s Stack) Connected(name string) (Machine, *Outpost) {
	s.T.Helper()
	machine := s.Enroll(name)
	return machine, s.Connect(machine)
}

func (s Stack) Send(wantStatus int, method, path, body string, into any) apitest.Answer {
	s.T.Helper()
	answer := s.Server.Send(method, path, body, s.Cookies...)
	if answer.Status != wantStatus {
		s.T.Fatalf("%s %s %s: status = %d, body = %s; want %d", method, path, body, answer.Status, answer.Body, wantStatus)
	}
	if into == nil {
		return answer
	}
	if err := json.Unmarshal([]byte(answer.Body), into); err != nil {
		s.T.Fatalf("%s %s answered %s: %v", method, path, answer.Body, err)
	}
	return answer
}

func (s Stack) Post(wantStatus int, path, body string, into any) {
	s.T.Helper()
	s.Send(wantStatus, http.MethodPost, path, body, into)
}

func (s Stack) Delete(path string) {
	s.T.Helper()
	s.Send(http.StatusNoContent, http.MethodDelete, path, "", nil)
}

func (s Stack) Status(into any) {
	s.T.Helper()
	s.StatusAt(statusPath, into)
}

func (s Stack) StatusAt(target string, into any) {
	s.T.Helper()
	answer := s.Server.Get(target, s.Cookies...)
	apitest.AssertFitsDocument(s.T, http.MethodGet, statusPath, answer)
	if err := json.Unmarshal([]byte(answer.Body), into); err != nil {
		s.T.Fatalf("GET %s answered %s: %v", target, answer.Body, err)
	}
}

func (s Stack) WaitUntil(what string, holds func() bool) {
	s.T.Helper()
	waittest.Until(s.T, what, holds)
}

func (s Stack) PostJSON(wantStatus int, path string, body, into any) {
	s.T.Helper()
	encoded := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			s.T.Fatal(err)
		}
		encoded = string(raw)
	}
	s.Post(wantStatus, path, encoded, into)
}

type ListedMachine struct {
	ID        int      `json:"id"`
	Connected bool     `json:"connected"`
	RTTMs     *float64 `json:"rtt_ms"`
}

func (s Stack) WaitUntilMachine(machine Machine, what string, holds func(listed ListedMachine) bool) {
	s.T.Helper()
	s.WaitUntil(fmt.Sprintf("machine %d %s", machine.ID, what), func() bool {
		var machines []ListedMachine
		answer := s.Server.Get("/api/machines", s.Cookies...)
		if err := json.Unmarshal([]byte(answer.Body), &machines); err != nil {
			s.T.Fatalf("GET /api/machines answered %s: %v", answer.Body, err)
		}
		for _, listed := range machines {
			if listed.ID == machine.ID && holds(listed) {
				return true
			}
		}
		return false
	})
}

func (s Stack) WaitUntilConnected(machine Machine) {
	s.T.Helper()
	s.WaitUntilMachine(machine, "is connected", func(listed ListedMachine) bool { return listed.Connected })
}

func (s Stack) WaitUntilDisconnected(machine Machine) {
	s.T.Helper()
	s.WaitUntilMachine(machine, "is disconnected", func(listed ListedMachine) bool { return !listed.Connected })
}

func (s Stack) WaitUntilItsPongWasHandled(machine Machine, outpost *Outpost) {
	s.T.Helper()
	outpost.Send(wire.Pong{TS: json.RawMessage("1")})
	s.WaitUntilAPongWasHandled(machine)
}

func (s Stack) WaitUntilAPongWasHandled(machine Machine) {
	s.T.Helper()
	s.WaitUntilMachine(machine, "had its pong handled", func(listed ListedMachine) bool { return listed.RTTMs != nil })
}
