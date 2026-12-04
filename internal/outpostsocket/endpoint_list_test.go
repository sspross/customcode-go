package outpostsocket_test

import (
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	movedURL           = "https://moved.example"
	outpostEndpointURL = "https://outposts.example:8443"
)

func (s stack) restartedWith(dependencies httpserver.Dependencies) stack {
	s.t.Helper()
	dependencies.Hub = outposthub.NewWithTiming(outposthub.Timing{})
	server := s.server.RestartedWith(s.t, dependencies)
	return stack{t: s.t, server: server, cookies: s.cookies, hub: dependencies.Hub, endpoint: fakeoutpost.Listen(s.t, server)}
}

func (s stack) helloOKFor(machine fakeoutpost.Machine) wire.HelloOK {
	s.t.Helper()
	outpost := fakeoutpost.Dial(s.t, s.endpoint)
	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: machine.Name})
	helloOK, isHelloOK := outpost.Next().(wire.HelloOK)
	if !isHelloOK {
		s.t.Fatalf("first frame is not hello_ok")
	}
	outpost.Disconnect()
	s.waitUntil("the Machine reads disconnected", func() bool { return !s.listedMachine(machine.ID).Connected })
	return helloOK
}

func (s stack) reenrollNeeded(machineID int) bool {
	s.t.Helper()
	listed := s.listedMachine(machineID).Outpost.ReenrollNeeded
	polled := s.polledMachines()[strconv.Itoa(machineID)].Outpost.ReenrollNeeded
	if listed != polled {
		s.t.Fatalf("machine %d: the list says reenroll_needed = %v, the status poll %v", machineID, listed, polled)
	}
	return listed
}

func (s stack) reenroll(machine fakeoutpost.Machine) (endpoints []string) {
	s.t.Helper()
	var minted struct {
		EnrollToken string `json:"enroll_token"`
	}
	answer := s.server.Send(http.MethodPost, machinesPath+"/"+strconv.Itoa(machine.ID)+"/enroll-token", "", s.cookies...)
	apitestDecode(s.t, answer.Body, &minted)
	var enrolled struct {
		Endpoints []string `json:"endpoints"`
	}
	answer = s.server.Send(http.MethodPost, "/api/outpost/enroll", `{"token":"`+minted.EnrollToken+`","hostname":"laptop"}`)
	apitestDecode(s.t, answer.Body, &enrolled)
	return enrolled.Endpoints
}

func TestAMachineOfflineDuringAURLChangeReadsReenrollUntilItIsReenrolled(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	stack.helloOKFor(machine)
	if stack.reenrollNeeded(machine.ID) {
		t.Fatal("a disconnected Machine holding the current list reads reenroll_needed")
	}

	moved := stack.restartedWith(httpserver.Dependencies{URL: movedURL})

	if !moved.reenrollNeeded(machine.ID) {
		t.Fatal("a Machine that was offline during the URL change does not read reenroll_needed")
	}
	if endpoints := moved.reenroll(machine); !reflect.DeepEqual(endpoints, []string{movedURL}) {
		t.Fatalf("re-enrolling answered the endpoints %v; want [%s]", endpoints, movedURL)
	}
	if moved.reenrollNeeded(machine.ID) {
		t.Fatal("a re-enrolled Machine still reads reenroll_needed")
	}
}

func TestAMachineThatReconnectsAfterAURLChangeIsSentTheNewListAndNeedsNoReenrollment(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	stack.helloOKFor(machine)
	moved := stack.restartedWith(httpserver.Dependencies{URL: movedURL})

	helloOK := moved.helloOKFor(machine)

	if !reflect.DeepEqual(helloOK.Endpoints, []string{movedURL}) {
		t.Fatalf("hello_ok carried the endpoints %v; want [%s]", helloOK.Endpoints, movedURL)
	}
	if moved.reenrollNeeded(machine.ID) {
		t.Fatal("a Machine that was sent the new list reads reenroll_needed after it disconnected")
	}
}

func TestAConnectedMachineNeverReadsReenroll(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	moved := stack.restartedWith(httpserver.Dependencies{URL: movedURL})

	moved.connect(machine)

	if moved.reenrollNeeded(machine.ID) {
		t.Fatal("a connected Machine reads reenroll_needed")
	}
}

func TestAMachineThatNeverEnrolledDoesNotReadReenroll(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	answer := stack.server.Send(http.MethodPost, machinesPath, `{"name":"vm"}`, stack.cookies...)
	var created struct {
		MachineID int `json:"machine_id"`
	}
	apitestDecode(t, answer.Body, &created)

	moved := stack.restartedWith(httpserver.Dependencies{URL: movedURL})

	if moved.reenrollNeeded(created.MachineID) {
		t.Fatal("a Machine that was never handed an endpoint list reads reenroll_needed")
	}
}

func TestASeparateOutpostEndpointReplacesTheURLInTheEndpointList(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	separate := stack.restartedWith(httpserver.Dependencies{URL: movedURL, OutpostURL: outpostEndpointURL + "/"})

	if helloOK := separate.helloOKFor(machine); !reflect.DeepEqual(helloOK.Endpoints, []string{outpostEndpointURL}) {
		t.Fatalf("hello_ok carried the endpoints %v; want [%s]", helloOK.Endpoints, outpostEndpointURL)
	}
	if endpoints := separate.reenroll(machine); !reflect.DeepEqual(endpoints, []string{outpostEndpointURL}) {
		t.Fatalf("enrolling answered the endpoints %v; want [%s]", endpoints, outpostEndpointURL)
	}
}
