package outpostsocket_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/version"
)

const (
	release             = "1.4.0-rc.1"
	waitSeconds         = 5
	pollEvery           = 5 * time.Millisecond
	quickPingInterval   = 20 * time.Millisecond
	quickHelloDeadline  = 100 * time.Millisecond
	normalClosure       = 1000
	unsupportedData     = 1003
	closeUnauthorized   = 4401
	closeSuperseded     = 4409
	machinesPath        = "/api/machines"
	statusPath          = "/api/status"
	unknownTypeFrame    = `{"type":"not_a_message_yet","anything":[1,2,3]}`
	misfitSpawnResult   = `{"type":"spawn_result","terminal_id":"seven"}`
	malformedFrame      = `{"type":"spawn_result",`
	nonObjectFrame      = `["spawn_result"]`
	helloWithoutSecrets = `{"type":"hello","credential":"","hostname":"laptop","terminals":[]}`
)

type stack struct {
	t        *testing.T
	server   apitest.Server
	cookies  []*http.Cookie
	hub      *outposthub.Hub
	endpoint string
}

func newStack(t *testing.T, timing outposthub.Timing) stack {
	t.Helper()
	before := version.Version
	version.Version = release
	t.Cleanup(func() { version.Version = before })
	hub := outposthub.NewWithTiming(timing)
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	return stack{t: t, server: server, cookies: server.LogIn(t), hub: hub, endpoint: fakeoutpost.Listen(t, server)}
}

func (s stack) enroll(name string) fakeoutpost.Machine {
	s.t.Helper()
	return fakeoutpost.Enroll(s.t, s.server, s.cookies, name)
}

func (s stack) connect(machine fakeoutpost.Machine) *fakeoutpost.Outpost {
	s.t.Helper()
	return fakeoutpost.Connect(s.t, s.endpoint, machine)
}

func (s stack) listedMachine(machineID int) api.MachineOut {
	s.t.Helper()
	answer := s.server.Get(machinesPath, s.cookies...)
	apitest.AssertFitsDocument(s.t, http.MethodGet, machinesPath, answer)
	var machines []api.MachineOut
	if err := json.Unmarshal([]byte(answer.Body), &machines); err != nil {
		s.t.Fatalf("GET %s answered %s: %v", machinesPath, answer.Body, err)
	}
	for _, machine := range machines {
		if machine.ID == machineID {
			return machine
		}
	}
	s.t.Fatalf("GET %s answered %s, which lacks machine %d", machinesPath, answer.Body, machineID)
	return api.MachineOut{}
}

func (s stack) polledMachines() map[string]api.MachineStatusOut {
	s.t.Helper()
	answer := s.server.Get(statusPath, s.cookies...)
	apitest.AssertFitsDocument(s.t, http.MethodGet, statusPath, answer)
	var status api.StatusOut
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatalf("GET %s answered %s: %v", statusPath, answer.Body, err)
	}
	return status.Machines
}

func (s stack) waitUntil(what string, holds func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for !holds() {
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(pollEvery)
	}
}

type recorded[T any] struct {
	lock   sync.Mutex
	values []T
}

func (r *recorded[T]) add(value T) {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.values = append(r.values, value)
}

func (r *recorded[T]) all() []T {
	r.lock.Lock()
	defer r.lock.Unlock()
	return append([]T{}, r.values...)
}

func apitestDecode(t *testing.T, body string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), into); err != nil {
		t.Fatalf("answer %s: %v", body, err)
	}
}
