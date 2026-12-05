package editortunnel_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/editortunnel"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	enablePath       = "/api/machines/{machine_id}/editor-tunnel/enable"
	restartPath      = "/api/machines/{machine_id}/editor-tunnel/restart"
	disablePath      = "/api/machines/{machine_id}/editor-tunnel/disable"
	fixedReportTime  = `"reported_at":"<time>"`
	laptopNotReached = `{"detail":"Machine 'laptop' is not connected: its Outpost must be dialed in before its editor tunnel can be changed."}` + "\n"
)

var (
	reportTime    = regexp.MustCompile(`"reported_at":"[^"]+"`)
	enableLaptop  = wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: "cc-laptop"}
	disableTunnel = wire.EditorTunnel{Action: wire.EditorTunnelDisable}
)

type stack struct {
	fakeoutpost.Stack
}

func newStack(t *testing.T) stack {
	t.Helper()
	return stack{fakeoutpost.NewStack(t)}
}

func (s stack) post(documentPath string, machineID int) apitest.Answer {
	s.T.Helper()
	return s.Server.Send(http.MethodPost, pathOf(documentPath, machineID), "", s.Cookies...)
}

func pathOf(documentPath string, machineID int) string {
	return regexp.MustCompile(`\{machine_id\}`).ReplaceAllString(documentPath, fmt.Sprint(machineID))
}

func (s stack) accepted(documentPath string, machineID int) {
	s.T.Helper()
	answer := s.post(documentPath, machineID)
	if answer.Status != http.StatusAccepted || answer.Body != "" {
		s.T.Fatalf("POST %s answered %d %q; want 202 without a body", pathOf(documentPath, machineID), answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.T, http.MethodPost, documentPath, answer)
}

func (s stack) refused(documentPath string, machineID, wantStatus int, wantBody string) {
	s.T.Helper()
	answer := s.post(documentPath, machineID)
	if answer.Status != wantStatus || answer.Body != wantBody {
		s.T.Errorf("POST %s answered %d %s; want %d %s", pathOf(documentPath, machineID), answer.Status, answer.Body, wantStatus, wantBody)
	}
}

func (s stack) tunnels() string {
	s.T.Helper()
	var status struct {
		Tunnels json.RawMessage `json:"tunnels"`
	}
	s.Status(&status)
	return reportTime.ReplaceAllString(string(status.Tunnels), fixedReportTime)
}

func (s stack) assertTunnels(want string) {
	s.T.Helper()
	if got := s.tunnels(); got != want {
		s.T.Errorf("the status poll's tunnels are %s; want %s", got, want)
	}
}

func (s stack) waitUntilTunnels(want string) {
	s.T.Helper()
	waittest.UntilEqual(s.T, "the status poll's tunnels", want, s.tunnels)
}

func expectNext(t *testing.T, outpost *fakeoutpost.Outpost, want wire.Message) {
	t.Helper()
	if got := outpost.Next(); got != want {
		t.Errorf("the Outpost got %#v, want %#v", got, want)
	}
}

func reported(state, rest string) string {
	return `"report":{"state":"` + state + `",` + rest + fixedReportTime + `}`
}

const nothingMore = `"device_code":"","verification_url":"","error":"",`

func TestThePollListsEveryMachineOffOnesIncluded(t *testing.T) {
	stack := newStack(t)
	stack.assertTunnels(`{}`)
	stack.Enroll("laptop")
	stack.Connected("vm")

	stack.assertTunnels(`{"1":{"enabled":false,"name":"","report":null},"2":{"enabled":false,"name":"","report":null}}`)
}

func TestEnableKeepsTheNameOnTheRowAndSendsItToTheOutpost(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")

	stack.accepted(enablePath, laptop.ID)

	expectNext(t, outpost, enableLaptop)
	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null}}`)
}

func TestTwoMachinesWhoseNamesSlugAlikeGetDistinctTunnels(t *testing.T) {
	stack := newStack(t)
	first, firstOutpost := stack.Connected("build box")
	second, secondOutpost := stack.Connected("build-box")

	stack.accepted(enablePath, first.ID)
	stack.accepted(enablePath, second.ID)

	expectNext(t, firstOutpost, wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: "cc-build-box-1"})
	expectNext(t, secondOutpost, wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: "cc-build-box-2"})
}

func TestEveryReportedStateShowsUpInThePoll(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	enabled := `{"1":{"enabled":true,"name":"cc-laptop",`

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelInstalling})
	stack.waitUntilTunnels(enabled + reported("installing", nothingMore) + `}}`)

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelAwaitingLogin, DeviceCode: "ABCD-1234", VerificationURL: "https://login.example/device"})
	stack.waitUntilTunnels(enabled + reported("awaiting_login", `"device_code":"ABCD-1234","verification_url":"https://login.example/device","error":"",`) + `}}`)

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	stack.waitUntilTunnels(enabled + reported("running", nothingMore) + `}}`)

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "the service did not start"})
	stack.waitUntilTunnels(enabled + reported("failed", `"device_code":"","verification_url":"","error":"the service did not start",`) + `}}`)
}

func TestAReportNamingAnUnknownStateIsDropped(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	running := `{"1":{"enabled":true,"name":"cc-laptop",` + reported("running", nothingMore) + `}}`
	stack.waitUntilTunnels(running)

	outpost.Send(wire.EditorTunnelStatus{State: "paused"})
	stack.WaitUntilItsPongWasHandled(laptop, outpost)

	stack.assertTunnels(running)
}

func TestEnableDropsTheReportFromBeforeIt(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "the download failed"})
	stack.waitUntilTunnels(`{"1":{"enabled":true,"name":"cc-laptop",` + reported("failed", `"device_code":"","verification_url":"","error":"the download failed",`) + `}}`)

	stack.accepted(enablePath, laptop.ID)

	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null}}`)
	expectNext(t, outpost, enableLaptop)
	expectNext(t, outpost, enableLaptop)
}

func TestRestartSendsTheNameOnTheRowAndKeepsTheRow(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)

	stack.accepted(restartPath, laptop.ID)

	expectNext(t, outpost, wire.EditorTunnel{Action: wire.EditorTunnelRestart, Name: "cc-laptop"})
	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null}}`)
}

func TestRestartOfATunnelThatIsNotEnabledIsRefusedAndSendsNothing(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")

	stack.refused(restartPath, laptop.ID, 409, `{"detail":"Machine 'laptop' has no editor tunnel enabled, so there is nothing to restart."}`+"\n")

	outpost.ExpectNothing()
}

func TestDisableClearsTheRowAndSendsDisable(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)

	stack.accepted(disablePath, laptop.ID)

	expectNext(t, outpost, disableTunnel)
	stack.assertTunnels(`{"1":{"enabled":false,"name":"","report":null}}`)
}

func TestADisconnectedMachineRefusesEveryChangeAndItsRowStays(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	outpost.Disconnect()
	enabled := `{"1":{"enabled":true,"name":"cc-laptop","report":null}}`
	waitUntilDisconnected(stack, laptop.ID)

	stack.refused(disablePath, laptop.ID, 409, laptopNotReached)
	stack.refused(restartPath, laptop.ID, 409, laptopNotReached)
	stack.assertTunnels(enabled)

	stack.Enroll("vm")
	stack.refused(enablePath, 2, 409, `{"detail":"Machine 'vm' is not connected: its Outpost must be dialed in before its editor tunnel can be changed."}`+"\n")
	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null},"2":{"enabled":false,"name":"","report":null}}`)
}

func waitUntilDisconnected(s stack, machineID int) {
	s.T.Helper()
	s.WaitUntil(fmt.Sprintf("Machine %d no longer counts as connected", machineID), func() bool {
		return s.post(restartPath, machineID).Status == http.StatusConflict
	})
}

func TestAnUnknownMachineIsNotFoundAndAPathThatIsNoNumberIsRefused(t *testing.T) {
	stack := newStack(t)
	for _, documentPath := range []string{enablePath, restartPath, disablePath} {
		stack.refused(documentPath, 7, 404, `{"detail":"Not Found"}`+"\n")
		answer := stack.Server.Send(http.MethodPost, regexp.MustCompile(`\{machine_id\}`).ReplaceAllString(documentPath, "laptop"), "", stack.Cookies...)
		if answer.Status != 422 {
			t.Errorf("POST %s with a name for the id answered %d, want 422", documentPath, answer.Status)
		}
	}
}

func TestWithoutASessionNothingIsChanged(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")

	answer := stack.Server.Send(http.MethodPost, pathOf(enablePath, laptop.ID), "")

	if answer.Status != http.StatusUnauthorized {
		t.Errorf("an enable without a session answered %d, want 401", answer.Status)
	}
	outpost.ExpectNothing()
	stack.assertTunnels(`{"1":{"enabled":false,"name":"","report":null}}`)
}

func TestAnEnableLostWithTheSocketIsSentAgainOnTheNextConnect(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	outpost.Disconnect()

	returned := stack.Connect(laptop)
	returned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})

	expectNext(t, returned, enableLaptop)
	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null}}`)
}

func TestADisableLostWithTheSocketIsSentAgainOnTheNextConnect(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	stack.accepted(disablePath, laptop.ID)
	outpost.Disconnect()

	returned := stack.Connect(laptop)
	returned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})

	expectNext(t, returned, disableTunnel)
}

func TestAConnectWhoseFirstReportAgreesWithTheRowSendsNothing(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	vm, vmOutpost := stack.Connected("vm")
	stack.accepted(enablePath, laptop.ID)
	outpost.Disconnect()
	vmOutpost.Disconnect()

	returned := stack.Connect(laptop)
	returned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	vmReturned := stack.Connect(vm)
	vmReturned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})

	returned.ExpectNothing()
	vmReturned.ExpectNothing()
}

func TestOnlyTheFirstReportOfAConnectionIsHeldAgainstTheRow(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	outpost.Disconnect()
	returned := stack.Connect(laptop)
	returned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	stack.waitUntilTunnels(`{"1":{"enabled":true,"name":"cc-laptop",` + reported("running", nothingMore) + `}}`)

	returned.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})

	returned.ExpectNothing()
}

func TestAChangeAskedForBeforeTheFirstReportIsNotOverruledByIt(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})

	outpost.ExpectNothing()
}

func TestAChangeAskedForWhileTheConnectHooksStillRunIsNotOverruledByTheFirstReport(t *testing.T) {
	hub := outposthub.New()
	connectHooksMayGoOn := make(chan struct{})
	testEnded := t.Context().Done()
	hub.OnConnect(func(context.Context, *outposthub.Connection, wire.Hello) {
		select {
		case <-connectHooksMayGoOn:
		case <-testEnded:
		}
	})
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	stack := stack{fakeoutpost.StackOver(t, server)}
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)
	close(connectHooksMayGoOn)

	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})

	outpost.ExpectNothing()
}

func TestRemovingAConnectedMachineWithATunnelSendsDisableBeforeTheUninstall(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)

	removed := stack.Server.Send(http.MethodDelete, "/api/machines/1?uninstall=true", "", stack.Cookies...)

	if removed.Status != http.StatusOK {
		t.Fatalf("the removal answered %d %s, want 200", removed.Status, removed.Body)
	}
	expectNext(t, outpost, disableTunnel)
	expectNext(t, outpost, wire.Uninstall{})
	stack.assertTunnels(`{}`)
}

func TestRemovingAMachineThatNeverHadATunnelSendsNoDisable(t *testing.T) {
	stack := newStack(t)
	_, outpost := stack.Connected("laptop")
	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelOff})
	stack.waitUntilTunnels(`{"1":{"enabled":false,"name":"",` + reported("off", nothingMore) + `}}`)

	removed := stack.Server.Send(http.MethodDelete, "/api/machines/1", "", stack.Cookies...)

	if removed.Status != http.StatusOK {
		t.Fatalf("the removal answered %d %s, want 200", removed.Status, removed.Body)
	}
	outpost.ExpectNothing()
}

func TestRemovingAMachineWhoseDisableNeverLandedStillSendsDisable(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	stack.accepted(disablePath, laptop.ID)
	outpost.Send(wire.EditorTunnelStatus{State: wire.EditorTunnelRunning})
	stack.waitUntilTunnels(`{"1":{"enabled":false,"name":"",` + reported("running", nothingMore) + `}}`)
	expectNext(t, outpost, enableLaptop)
	expectNext(t, outpost, disableTunnel)

	stack.Server.Send(http.MethodDelete, "/api/machines/1", "", stack.Cookies...)

	expectNext(t, outpost, disableTunnel)
}

func TestRemovingADisconnectedMachineWithATunnelSucceedsAndARefusedRemovalSendsNothing(t *testing.T) {
	stack := newStack(t)
	laptop, outpost := stack.Connected("laptop")
	stack.accepted(enablePath, laptop.ID)
	expectNext(t, outpost, enableLaptop)
	project := stack.Server.Send(http.MethodPost, "/api/projects", `{"name":"website","machine_id":1,"remote_dir":"~/website"}`, stack.Cookies...)
	if project.Status != http.StatusCreated {
		t.Fatalf("creating the Project answered %d %s", project.Status, project.Body)
	}

	refused := stack.Server.Send(http.MethodDelete, "/api/machines/1", "", stack.Cookies...)

	if refused.Status != http.StatusConflict {
		t.Fatalf("removing a Machine with a Project answered %d, want 409", refused.Status)
	}
	outpost.ExpectNothing()
	stack.assertTunnels(`{"1":{"enabled":true,"name":"cc-laptop","report":null}}`)

	stack.Server.Send(http.MethodDelete, "/api/projects/1", "", stack.Cookies...)
	outpost.Disconnect()
	waitUntilDisconnected(stack, laptop.ID)
	removed := stack.Server.Send(http.MethodDelete, "/api/machines/1", "", stack.Cookies...)
	if removed.Status != http.StatusOK {
		t.Errorf("removing the disconnected Machine answered %d %s, want 200", removed.Status, removed.Body)
	}
}
