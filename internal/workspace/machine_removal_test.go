package workspace_test

import (
	"context"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	machinePath        = "/api/machines/{machine_id}"
	removedAndSent     = `{"uninstall_sent":true,"uninstall_acknowledged":true,"uninstall_command":"~/.customcode/outpost/outpost uninstall"}` + "\n"
	removedUnanswered  = `{"uninstall_sent":true,"uninstall_acknowledged":false,"uninstall_command":"~/.customcode/outpost/outpost uninstall"}` + "\n"
	removedWithoutSend = `{"uninstall_sent":false,"uninstall_acknowledged":false,"uninstall_command":"~/.customcode/outpost/outpost uninstall"}` + "\n"
	noMachinesLeft     = "[]\n"
)

func TestRemovingAConnectedMachineWithUninstallSendsItToTheOutpostAndTheRowIsGone(t *testing.T) {
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, api.endpoint, laptop)

	removed := api.sendFitting(machinePath, "DELETE", "/api/machines/1?uninstall=true", "")

	assertAnswer(t, removed, 200, removedAndSent)
	if message := outpost.Next(); message != (wire.Uninstall{}) {
		t.Errorf("the Outpost got %#v, want uninstall", message)
	}
	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, noMachinesLeft)
}

func TestAnOutpostThatDoesNotAnswerTheUninstallIsReportedAsSentButNotAcknowledged(t *testing.T) {
	workspace.WaitForAnUninstallAnswer(t, 50*time.Millisecond)
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, api.endpoint, laptop)
	outpost.IgnoreUninstall()

	removed := api.sendFitting(machinePath, "DELETE", "/api/machines/1?uninstall=true", "")

	assertAnswer(t, removed, 200, removedUnanswered)
	if message := outpost.Next(); message != (wire.Uninstall{}) {
		t.Errorf("the Outpost got %#v, want uninstall", message)
	}
}

func TestAnUninstallAnswerOfAnotherMachineAcknowledgesNothing(t *testing.T) {
	workspace.WaitForAnUninstallAnswer(t, 50*time.Millisecond)
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Connect(t, api.endpoint, fakeoutpost.Enroll(t, api.server, api.cookies, "laptop"))
	laptop.IgnoreUninstall()
	vm := fakeoutpost.Connect(t, api.endpoint, fakeoutpost.Enroll(t, api.server, api.cookies, "vm"))
	vm.Send(wire.UninstallStarted{})
	vm.Send(wire.Pong{})

	removed := api.sendFitting(machinePath, "DELETE", "/api/machines/1?uninstall=true", "")

	assertAnswer(t, removed, 200, removedUnanswered)
}

func TestRemovingAConnectedMachineWithoutUninstallOnlyRemovesTheRow(t *testing.T) {
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Connect(t, api.endpoint, fakeoutpost.Enroll(t, api.server, api.cookies, "laptop"))
	vm := fakeoutpost.Connect(t, api.endpoint, fakeoutpost.Enroll(t, api.server, api.cookies, "vm"))

	assertAnswer(t, api.sendFitting(machinePath, "DELETE", "/api/machines/1", ""), 200, removedWithoutSend)
	assertAnswer(t, api.sendFitting(machinePath, "DELETE", "/api/machines/2?uninstall=false", ""), 200, removedWithoutSend)

	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, noMachinesLeft)
	laptop.ExpectNothing()
	vm.ExpectNothing()
}

func TestRemovingADisconnectedMachineAnswersTheCommandToRunThereLater(t *testing.T) {
	api := loggedInWithHub(t)
	fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")

	removed := api.sendFitting(machinePath, "DELETE", "/api/machines/1?uninstall=true", "")

	assertAnswer(t, removed, 200, removedWithoutSend)
	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, noMachinesLeft)
}

func TestARefusedRemovalSendsNoUninstall(t *testing.T) {
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, api.endpoint, laptop)
	api.mustSend(201, "POST", "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`)

	refused := api.send("DELETE", "/api/machines/1?uninstall=true", "")

	assertAnswer(t, refused, 409, `{"detail":"Machine 'laptop' still has 1 Project(s) pointing at it — move or delete them first."}`+"\n")
	outpost.ExpectNothing()
}

func TestAnUninstallFlagThatIsNoBooleanIsRefused(t *testing.T) {
	api := loggedInWithHub(t)
	api.mustSend(201, "POST", "/api/machines", `{"name":"laptop"}`)

	refused := api.send("DELETE", "/api/machines/1?uninstall=maybe", "")

	assertAnswer(t, refused, 422, `{"detail":[{"type":"bool_parsing","loc":["query","uninstall"],`+
		`"msg":"Input should be a valid boolean, unable to interpret input"}]}`+"\n")
	api.mustSend(200, "DELETE", "/api/machines/1", "")
}

func TestTheUninstallReachesTheOutpostOnTheConnectionItAuthenticatedBeforeTheCredentialIsForgotten(t *testing.T) {
	api := loggedInWithHub(t)
	laptop := fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, api.endpoint, laptop)

	api.mustSend(200, "DELETE", "/api/machines/1?uninstall=true", "")

	if message := outpost.Next(); message != (wire.Uninstall{}) {
		t.Fatalf("the Outpost got %#v, want uninstall", message)
	}
	returning := fakeoutpost.Dial(t, api.endpoint)
	returning.Send(wire.Hello{Credential: laptop.Credential, Hostname: laptop.Name})
	if code := returning.CloseCode(); code != wire.CloseUnauthenticated {
		t.Errorf("a hello with the removed Machine's credential was closed with %d, want %d", code, wire.CloseUnauthenticated)
	}
}

func TestWhatARemovalOwesTheMachineIsSentBeforeTheUninstall(t *testing.T) {
	hub := outposthub.New()
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	api := connectedAPI{client: client{t: t, server: server, cookies: server.LogIn(t)}, endpoint: fakeoutpost.Listen(t, server)}
	laptop := fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	fakeoutpost.Enroll(t, api.server, api.cookies, "vm")
	outpost := fakeoutpost.Connect(t, api.endpoint, laptop)
	var removals []workspace.MachineRemoval
	workspace.BeforeMachineRemoval(hub, func(_ context.Context, removal workspace.MachineRemoval) {
		removals = append(removals, removal)
		if removal.Connection != nil {
			_ = removal.Connection.Send(wire.Kill{TerminalID: 7})
		}
	})

	api.mustSend(200, "DELETE", "/api/machines/1?uninstall=true", "")
	api.mustSend(200, "DELETE", "/api/machines/2", "")

	if message := outpost.Next(); message != (wire.Kill{TerminalID: 7}) {
		t.Errorf("the Outpost first got %#v, want what the removal hook sent", message)
	}
	if message := outpost.Next(); message != (wire.Uninstall{}) {
		t.Errorf("the Outpost then got %#v, want uninstall", message)
	}
	if len(removals) != 2 || removals[0].MachineID != 1 || removals[0].MachineName != "laptop" || removals[0].Connection == nil ||
		removals[1].MachineID != 2 || removals[1].MachineName != "vm" || removals[1].Connection != nil {
		t.Errorf("the hook saw %+v, want laptop with its connection and then vm without one", removals)
	}
}

func TestARemovalHookStillReadsTheRowOfTheMachineBeingRemoved(t *testing.T) {
	hub := outposthub.New()
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	api := connectedAPI{client: client{t: t, server: server, cookies: server.LogIn(t)}, endpoint: fakeoutpost.Listen(t, server)}
	fakeoutpost.Enroll(t, api.server, api.cookies, "laptop")
	nameOnTheRow := ""
	workspace.BeforeMachineRemoval(hub, func(ctx context.Context, removal workspace.MachineRemoval) {
		_ = removal.Transaction.QueryRowContext(ctx, "SELECT name FROM machine WHERE id = ?", removal.MachineID).Scan(&nameOnTheRow)
	})

	api.mustSend(200, "DELETE", "/api/machines/1", "")

	if nameOnTheRow != "laptop" {
		t.Errorf("the hook read the name %q from the row, want laptop", nameOnTheRow)
	}
	assertAnswer(t, api.send("GET", "/api/machines", ""), 200, noMachinesLeft)
}
