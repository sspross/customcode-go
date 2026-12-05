package upgradepolicy_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/outpostdist"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/upgradepolicy"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	upgradeOperation  = "/api/machines/{machine_id}/upgrade"
	release           = "1.4.0"
	olderRelease      = "1.3.9"
	newerRelease      = "1.4.1"
	waitSeconds       = 5
	websiteDirectory  = "~/website"
	hashOfTheOldBuild = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	notConnected      = `{"detail":"Machine 'laptop' is not connected."}`
	notFound          = `{"detail":"Not Found"}`
)

type stack struct {
	fakeoutpost.Stack
}

func TestMain(m *testing.M) {
	version.Version = release
	os.Exit(m.Run())
}

func newStack(t *testing.T) stack {
	t.Helper()
	server := apitest.NewServer(t)
	return stack{fakeoutpost.StackOver(t, server)}
}

type workplace struct {
	machine    fakeoutpost.Machine
	sessionID  int
	terminalID int
}

func (s stack) workplace() workplace {
	s.T.Helper()
	machine := s.Enroll("laptop")
	var project struct {
		ID int `json:"id"`
	}
	s.Post(http.StatusCreated, "/api/projects",
		fmt.Sprintf(`{"name":"website","machine_id":%d,"remote_dir":%q}`, machine.ID, websiteDirectory), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.Send(http.StatusOK, http.MethodPost, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	return workplace{machine: machine, sessionID: opened.SessionID, terminalID: s.newTerminal(opened.SessionID)}
}

func (s stack) newTerminal(sessionID int) int {
	s.T.Helper()
	var terminal struct {
		ID int `json:"id"`
	}
	s.Send(http.StatusCreated, http.MethodPost, fmt.Sprintf("/api/sessions/%d/terminals", sessionID), "", &terminal)
	return terminal.ID
}

func (s stack) connectReporting(machine fakeoutpost.Machine, hello wire.Hello) *fakeoutpost.Outpost {
	s.T.Helper()
	hello.Credential, hello.Hostname = machine.Credential, machine.Name
	outpost := fakeoutpost.Dial(s.T, s.Endpoint)
	outpost.Send(hello)
	if _, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		s.T.Fatalf("the hello %+v was not answered with hello_ok", hello)
	}
	return outpost
}

func outpostOf(outpostVersion string, running ...int) wire.Hello {
	hello := wire.Hello{Version: outpostVersion, OS: "linux", Arch: "arm64", SHA256: hashOfTheOldBuild}
	for _, terminalID := range running {
		hello.Terminals = append(hello.Terminals, wire.HelloTerminal{TerminalID: uint32(terminalID), Alive: true})
	}
	return hello
}

func (s stack) connectRunning(place workplace, outpostVersion string) *fakeoutpost.Outpost {
	s.T.Helper()
	outpost := s.connectReporting(place.machine, outpostOf(outpostVersion, place.terminalID))
	expectMessage(s.T, outpost, wire.Attach{TerminalID: uint32(place.terminalID)})
	expectMessage(s.T, outpost, wire.Resume{TerminalID: uint32(place.terminalID)})
	return outpost
}

func expectMessage(t *testing.T, outpost *fakeoutpost.Outpost, want wire.Message) {
	t.Helper()
	if got := outpost.Next(); got != want {
		t.Fatalf("the Outpost got %#v; want %#v", got, want)
	}
}

func (s stack) upgradeTo(platform string) wire.Upgrade {
	s.T.Helper()
	path := "/outpost/bin/" + platform
	answer := s.Server.Get(path)
	if answer.Status != http.StatusOK {
		s.T.Fatalf("GET %s: status = %d", path, answer.Status)
	}
	sum := sha256.Sum256([]byte(answer.Body))
	return wire.Upgrade{URL: path, SHA256: hex.EncodeToString(sum[:]), Version: release}
}

func upgradePath(machineID int) string {
	return fmt.Sprintf("/api/machines/%d/upgrade", machineID)
}

func (s stack) runningTerminals(machine fakeoutpost.Machine) int {
	s.T.Helper()
	var preview api.OutpostUpgradeOut
	answer := s.Send(http.StatusOK, http.MethodGet, upgradePath(machine.ID), "", &preview)
	apitest.AssertFitsDocument(s.T, http.MethodGet, upgradeOperation, answer)
	return preview.RunningTerminals
}

func (s stack) waitUntilDisconnected(machine fakeoutpost.Machine) {
	s.T.Helper()
	s.WaitUntil(fmt.Sprintf("machine %d is disconnected", machine.ID), func() bool {
		return s.Server.Send(http.MethodPost, upgradePath(machine.ID), "", s.Cookies...).Status == http.StatusConflict
	})
}

func (s stack) view(terminalID int) {
	s.T.Helper()
	header := http.Header{"Origin": {apitest.ServerURL}}
	for _, cookie := range s.Cookies {
		header.Add("Cookie", cookie.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	defer cancel()
	target := "ws" + strings.TrimPrefix(s.Endpoint, "http") + fmt.Sprintf("/ws/terminal/%d/", terminalID)
	socket, _, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPHeader: header}) //nolint:bodyclose // the library closes the handshake body
	if err != nil {
		s.T.Fatalf("viewer of terminal %d: %v", terminalID, err)
	}
	s.T.Cleanup(func() { _ = socket.CloseNow() })
}

func TestAnOlderOutpostWithoutARunningTerminalIsSentTheUpgradeRightAfterConnect(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	outpost := stack.connectReporting(place.machine, outpostOf(olderRelease))

	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
	outpost.ExpectNothing()
}

func TestTheUpgradeNamesTheBuildOfTheOutpostsOwnPlatform(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	outpost := stack.connectReporting(place.machine, wire.Hello{Version: "1.4.0-rc.1", OS: "darwin", Arch: "amd64"})

	expectMessage(t, outpost, stack.upgradeTo("darwin-amd64"))
}

func TestAnOlderOutpostWithARunningTerminalIsUpgradedOnlyWhenThatTerminalExits(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	outpost := stack.connectRunning(place, olderRelease)

	outpost.ExpectNothing()
	if got := stack.runningTerminals(place.machine); got != 1 {
		t.Fatalf("running terminals = %d; want 1", got)
	}
	exitCode := 0
	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID), ExitCode: &exitCode})
	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
	if got := stack.runningTerminals(place.machine); got != 0 {
		t.Fatalf("running terminals after the exit = %d; want 0", got)
	}
}

func TestTheUpgradeWaitsForTheLastOfSeveralRunningTerminals(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	second := stack.newTerminal(place.sessionID)
	outpost := stack.connectReporting(place.machine, outpostOf(olderRelease, place.terminalID, second))
	for range 4 {
		outpost.Next()
	}
	if got := stack.runningTerminals(place.machine); got != 2 {
		t.Fatalf("running terminals = %d; want 2", got)
	}

	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID)})
	outpost.ExpectNothing()

	outpost.Send(wire.Exit{TerminalID: uint32(second)})
	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
}

func TestRemovingTheLastRunningTerminalUpgradesAnOlderOutpost(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectRunning(place, olderRelease)

	stack.Send(http.StatusNoContent, http.MethodDelete, fmt.Sprintf("/api/terminals/%d", place.terminalID), "", nil)

	expectMessage(t, outpost, wire.Kill{TerminalID: uint32(place.terminalID)})
	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
}

func TestATerminalSpawnedThroughAViewerCountsAsRunning(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, outpostOf(release))

	stack.view(place.terminalID)

	if _, isSpawn := outpost.Next().(wire.Spawn); !isSpawn {
		t.Fatal("the Outpost was not asked to spawn")
	}
	if got := stack.runningTerminals(place.machine); got != 1 {
		t.Fatalf("running terminals = %d; want 1", got)
	}
}

func TestAnOutpostThatIsNotOlderIsNeverUpgradedOnItsOwn(t *testing.T) {
	for _, outpostVersion := range []string{newerRelease, release, "dev", ""} {
		t.Run("version "+outpostVersion, func(t *testing.T) {
			stack := newStack(t)
			place := stack.workplace()

			outpost := stack.connectRunning(place, outpostVersion)
			outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID)})

			outpost.ExpectNothing()
		})
	}
}

func TestAnOutpostOfAPlatformTheServerHasNoBuildForIsNotUpgraded(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	outpost := stack.connectReporting(place.machine, wire.Hello{Version: olderRelease, OS: "freebsd", Arch: "riscv64"})

	outpost.ExpectNothing()
	answer := stack.Send(http.StatusConflict, http.MethodPost, upgradePath(place.machine.ID), "", nil)
	if want := `{"detail":"This server has no Outpost build for the platform of 'laptop'."}`; strings.TrimSpace(answer.Body) != want {
		t.Fatalf("body = %s; want %s", answer.Body, want)
	}
}

func TestAnOutpostIsOfferedTheUpgradeOncePerConnection(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.connectRunning(place, olderRelease).Disconnect()
	stack.waitUntilDisconnected(place.machine)

	hello := outpostOf(olderRelease)
	hello.Terminals = wire.HelloTerminals{{TerminalID: uint32(place.terminalID), Alive: false}}
	outpost := stack.connectReporting(place.machine, hello)

	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
	outpost.ExpectNothing()
}

func TestTheButtonUpgradesAnOutpostWhateverRunsOnItAndWhateverItsVersion(t *testing.T) {
	for _, outpostVersion := range []string{olderRelease, newerRelease, release, "dev"} {
		t.Run("version "+outpostVersion, func(t *testing.T) {
			stack := newStack(t)
			place := stack.workplace()
			outpost := stack.connectRunning(place, outpostVersion)

			answer := stack.Send(http.StatusAccepted, http.MethodPost, upgradePath(place.machine.ID), "", nil)

			apitest.AssertFitsDocument(t, http.MethodPost, upgradeOperation, answer)
			if answer.Body != "" {
				t.Fatalf("body = %q; want none", answer.Body)
			}
			askedFor := stack.upgradeTo("linux-arm64")
			askedFor.Retry = true
			expectMessage(t, outpost, askedFor)
		})
	}
}

func TestTheButtonAnswersConflictForADisconnectedMachine(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	answer := stack.Send(http.StatusConflict, http.MethodPost, upgradePath(place.machine.ID), "", nil)

	if strings.TrimSpace(answer.Body) != notConnected {
		t.Fatalf("body = %s; want %s", answer.Body, notConnected)
	}
}

func TestTheButtonAndItsPreviewAnswerNotFoundForAnUnknownMachine(t *testing.T) {
	stack := newStack(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		answer := stack.Send(http.StatusNotFound, method, upgradePath(999), "", nil)
		if strings.TrimSpace(answer.Body) != notFound {
			t.Fatalf("%s body = %s; want %s", method, answer.Body, notFound)
		}
	}
}

func TestTheUpgradeNeedsALogin(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if answer := stack.Server.Send(method, upgradePath(place.machine.ID), ""); answer.Status != http.StatusUnauthorized {
			t.Fatalf("%s without a session: status = %d; want 401", method, answer.Status)
		}
	}
}

func TestADisconnectedMachineCountsNoRunningTerminal(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.connectRunning(place, release).Disconnect()
	stack.waitUntilDisconnected(place.machine)

	if got := stack.runningTerminals(place.machine); got != 0 {
		t.Fatalf("running terminals of a disconnected machine = %d; want 0", got)
	}
}

func (s stack) failed(target wire.Upgrade) wire.UpgradeFailed {
	return wire.UpgradeFailed{Version: target.Version, SHA256: target.SHA256, Error: "the new build failed its self-test"}
}

func TestATargetTheOutpostReportedAsFailedIsNotSentAgainOnItsOwn(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := stack.upgradeTo("linux-arm64")
	first := stack.connectReporting(place.machine, outpostOf(olderRelease))
	expectMessage(t, first, target)
	first.Send(stack.failed(target))
	first.Disconnect()
	stack.waitUntilDisconnected(place.machine)

	outpost := stack.connectRunning(place, olderRelease)
	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID)})

	outpost.ExpectNothing()
}

func TestTheButtonStillSendsATargetReportedAsFailed(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := stack.upgradeTo("linux-arm64")
	outpost := stack.connectRunning(place, olderRelease)
	outpost.Send(stack.failed(target))

	stack.Send(http.StatusAccepted, http.MethodPost, upgradePath(place.machine.ID), "", nil)

	target.Retry = true
	expectMessage(t, outpost, target)
}

func (s stack) shownUpgradeFailures() map[string]api.OutpostUpgradeFailureOut {
	s.T.Helper()
	var status api.StatusOut
	answer := s.Send(http.StatusOK, http.MethodGet, "/api/status", "", &status)
	apitest.AssertFitsDocument(s.T, http.MethodGet, "/api/status", answer)
	return status.OutpostUpgradeFailures
}

func (s stack) waitUntilShownUpgradeFailures(want map[string]api.OutpostUpgradeFailureOut) {
	s.T.Helper()
	var shown map[string]api.OutpostUpgradeFailureOut
	reached := waittest.HoldsWithin(waittest.DefaultWait, func() bool {
		shown = s.shownUpgradeFailures()
		return reflect.DeepEqual(shown, want)
	})
	if !reached {
		s.T.Fatalf("upgrade failures of the status poll = %#v; want %#v", shown, want)
	}
}

func TestAFailedUpgradeIsShownWithTheOutpostsErrorUntilTheUserAsksAgain(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := stack.upgradeTo("linux-arm64")
	outpost := stack.connectRunning(place, olderRelease)
	if shown := stack.shownUpgradeFailures(); len(shown) != 0 {
		t.Fatalf("upgrade failures before any report = %#v; want none", shown)
	}

	outpost.Send(stack.failed(target))

	stack.waitUntilShownUpgradeFailures(map[string]api.OutpostUpgradeFailureOut{
		strconv.Itoa(place.machine.ID): {Version: release, Error: "the new build failed its self-test"},
	})

	stack.Send(http.StatusAccepted, http.MethodPost, upgradePath(place.machine.ID), "", nil)

	if shown := stack.shownUpgradeFailures(); len(shown) != 0 {
		t.Fatalf("upgrade failures after the button = %#v; want none while the retry runs", shown)
	}
}

func TestAFailedUpgradeIsNoLongerShownOnceTheOutpostRunsTheServersVersion(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := stack.upgradeTo("linux-arm64")
	older := stack.connectRunning(place, olderRelease)
	older.Send(stack.failed(target))
	stack.waitUntilShownUpgradeFailures(map[string]api.OutpostUpgradeFailureOut{
		strconv.Itoa(place.machine.ID): {Version: release, Error: "the new build failed its self-test"},
	})

	stack.connectReporting(place.machine, outpostOf(release))

	stack.waitUntilShownUpgradeFailures(map[string]api.OutpostUpgradeFailureOut{})
}

func TestAFailedTargetOfAnotherHashDoesNotHoldBackTheBuildServedNow(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectRunning(place, olderRelease)
	outpost.Send(wire.UpgradeFailed{Version: "1.3.10", SHA256: hashOfTheOldBuild, Error: "the new build failed its self-test"})

	outpost.Send(wire.Exit{TerminalID: uint32(place.terminalID)})

	expectMessage(t, outpost, stack.upgradeTo("linux-arm64"))
}

func TestAFailureOneMachineReportedDoesNotHoldBackAnother(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	target := stack.upgradeTo("linux-arm64")
	first := stack.connectReporting(place.machine, outpostOf(olderRelease))
	expectMessage(t, first, target)
	first.Send(stack.failed(target))
	first.Send(wire.Pong{})
	other := stack.Enroll("vm")

	expectMessage(t, stack.connectReporting(other, outpostOf(olderRelease)), target)
}
