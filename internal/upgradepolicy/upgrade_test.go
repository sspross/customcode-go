package upgradepolicy_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	upgradeOperation  = "/api/machines/{machine_id}/upgrade"
	release           = "1.4.0"
	olderRelease      = "1.3.9"
	newerRelease      = "1.4.1"
	waitSeconds       = 5
	pollMilliseconds  = 5
	websiteDirectory  = "~/website"
	hashOfTheOldBuild = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	notConnected      = `{"detail":"Machine 'laptop' is not connected."}`
	notFound          = `{"detail":"Not Found"}`
)

type stack struct {
	t        *testing.T
	server   apitest.Server
	cookies  []*http.Cookie
	endpoint string
}

func TestMain(m *testing.M) {
	version.Version = release
	os.Exit(m.Run())
}

func newStack(t *testing.T) stack {
	t.Helper()
	server := apitest.NewServer(t)
	return stack{t: t, server: server, cookies: server.LogIn(t), endpoint: fakeoutpost.Listen(t, server)}
}

func (s stack) send(method, path, body string, wantStatus int, into any) apitest.Answer {
	s.t.Helper()
	answer := s.server.Send(method, path, body, s.cookies...)
	if answer.Status != wantStatus {
		s.t.Fatalf("%s %s: status = %d, body = %s; want %d", method, path, answer.Status, answer.Body, wantStatus)
	}
	if into != nil {
		if err := json.Unmarshal([]byte(answer.Body), into); err != nil {
			s.t.Fatalf("%s %s answered %s: %v", method, path, answer.Body, err)
		}
	}
	return answer
}

type workplace struct {
	machine    fakeoutpost.Machine
	sessionID  int
	terminalID int
}

func (s stack) workplace() workplace {
	s.t.Helper()
	machine := fakeoutpost.Enroll(s.t, s.server, s.cookies, "laptop")
	var project struct {
		ID int `json:"id"`
	}
	s.send(http.MethodPost, "/api/projects",
		fmt.Sprintf(`{"name":"website","machine_id":%d,"remote_dir":%q}`, machine.ID, websiteDirectory), http.StatusCreated, &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.send(http.MethodPost, fmt.Sprintf("/api/projects/%d/open", project.ID), "", http.StatusOK, &opened)
	return workplace{machine: machine, sessionID: opened.SessionID, terminalID: s.newTerminal(opened.SessionID)}
}

func (s stack) newTerminal(sessionID int) int {
	s.t.Helper()
	var terminal struct {
		ID int `json:"id"`
	}
	s.send(http.MethodPost, fmt.Sprintf("/api/sessions/%d/terminals", sessionID), "", http.StatusCreated, &terminal)
	return terminal.ID
}

func (s stack) connectReporting(machine fakeoutpost.Machine, hello wire.Hello) *fakeoutpost.Outpost {
	s.t.Helper()
	hello.Credential, hello.Hostname = machine.Credential, machine.Name
	outpost := fakeoutpost.Dial(s.t, s.endpoint)
	outpost.Send(hello)
	if _, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		s.t.Fatalf("the hello %+v was not answered with hello_ok", hello)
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
	s.t.Helper()
	outpost := s.connectReporting(place.machine, outpostOf(outpostVersion, place.terminalID))
	expectMessage(s.t, outpost, wire.Attach{TerminalID: uint32(place.terminalID)})
	expectMessage(s.t, outpost, wire.Resume{TerminalID: uint32(place.terminalID)})
	return outpost
}

func expectMessage(t *testing.T, outpost *fakeoutpost.Outpost, want wire.Message) {
	t.Helper()
	if got := outpost.Next(); got != want {
		t.Fatalf("the Outpost got %#v; want %#v", got, want)
	}
}

func (s stack) upgradeTo(platform string) wire.Upgrade {
	s.t.Helper()
	path := "/outpost/bin/" + platform
	answer := s.server.Get(path)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("GET %s: status = %d", path, answer.Status)
	}
	sum := sha256.Sum256([]byte(answer.Body))
	return wire.Upgrade{URL: path, SHA256: hex.EncodeToString(sum[:]), Version: release}
}

func upgradePath(machineID int) string {
	return fmt.Sprintf("/api/machines/%d/upgrade", machineID)
}

func (s stack) runningTerminals(machine fakeoutpost.Machine) int {
	s.t.Helper()
	var preview api.OutpostUpgradeOut
	answer := s.send(http.MethodGet, upgradePath(machine.ID), "", http.StatusOK, &preview)
	apitest.AssertFitsDocument(s.t, http.MethodGet, upgradeOperation, answer)
	return preview.RunningTerminals
}

func (s stack) waitUntilDisconnected(machine fakeoutpost.Machine) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if s.server.Send(http.MethodPost, upgradePath(machine.ID), "", s.cookies...).Status == http.StatusConflict {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("timed out waiting until machine %d is disconnected", machine.ID)
}

func (s stack) view(terminalID int) {
	s.t.Helper()
	header := http.Header{"Origin": {apitest.ServerURL}}
	for _, cookie := range s.cookies {
		header.Add("Cookie", cookie.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	defer cancel()
	target := "ws" + strings.TrimPrefix(s.endpoint, "http") + fmt.Sprintf("/ws/terminal/%d/", terminalID)
	socket, _, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPHeader: header}) //nolint:bodyclose // the library closes the handshake body
	if err != nil {
		s.t.Fatalf("viewer of terminal %d: %v", terminalID, err)
	}
	s.t.Cleanup(func() { _ = socket.CloseNow() })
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

	stack.send(http.MethodDelete, fmt.Sprintf("/api/terminals/%d", place.terminalID), "", http.StatusNoContent, nil)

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
	answer := stack.send(http.MethodPost, upgradePath(place.machine.ID), "", http.StatusConflict, nil)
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

			answer := stack.send(http.MethodPost, upgradePath(place.machine.ID), "", http.StatusAccepted, nil)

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

	answer := stack.send(http.MethodPost, upgradePath(place.machine.ID), "", http.StatusConflict, nil)

	if strings.TrimSpace(answer.Body) != notConnected {
		t.Fatalf("body = %s; want %s", answer.Body, notConnected)
	}
}

func TestTheButtonAndItsPreviewAnswerNotFoundForAnUnknownMachine(t *testing.T) {
	stack := newStack(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		answer := stack.send(method, upgradePath(999), "", http.StatusNotFound, nil)
		if strings.TrimSpace(answer.Body) != notFound {
			t.Fatalf("%s body = %s; want %s", method, answer.Body, notFound)
		}
	}
}

func TestTheUpgradeNeedsALogin(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if answer := stack.server.Send(method, upgradePath(place.machine.ID), ""); answer.Status != http.StatusUnauthorized {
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

	stack.send(http.MethodPost, upgradePath(place.machine.ID), "", http.StatusAccepted, nil)

	target.Retry = true
	expectMessage(t, outpost, target)
}

func (s stack) shownUpgradeFailures() map[string]api.OutpostUpgradeFailureOut {
	s.t.Helper()
	var status api.StatusOut
	answer := s.send(http.MethodGet, "/api/status", "", http.StatusOK, &status)
	apitest.AssertFitsDocument(s.t, http.MethodGet, "/api/status", answer)
	return status.OutpostUpgradeFailures
}

func (s stack) waitUntilShownUpgradeFailures(want map[string]api.OutpostUpgradeFailureOut) {
	s.t.Helper()
	var shown map[string]api.OutpostUpgradeFailureOut
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if shown = s.shownUpgradeFailures(); reflect.DeepEqual(shown, want) {
			return
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("upgrade failures of the status poll = %#v; want %#v", shown, want)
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

	stack.send(http.MethodPost, upgradePath(place.machine.ID), "", http.StatusAccepted, nil)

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
	other := fakeoutpost.Enroll(t, stack.server, stack.cookies, "vm")

	expectMessage(t, stack.connectReporting(other, outpostOf(olderRelease)), target)
}
