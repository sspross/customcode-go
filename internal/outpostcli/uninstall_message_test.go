package outpostcli_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostcli"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

type removableMachine struct {
	t        *testing.T
	server   apitest.Server
	fixture  *uninstallFixture
	log      *bytes.Buffer
	finished chan struct{}

	logWhenTheServiceWasStopped *string
}

func connectRemovableMachine(t *testing.T, operatingSystem string) removableMachine {
	t.Helper()
	server := apitest.NewServer(t)
	cookies := server.LogIn(t)
	laptop := fakeoutpost.Enroll(t, server, cookies, "laptop")
	fixture := newUninstallFixture(t, operatingSystem)
	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, nil))
	client, err := outpost.New(
		outpost.Config{Endpoints: []string{fakeoutpost.Listen(t, server)}, Credential: laptop.Credential},
		outpost.Options{Hostname: laptop.Name, Logger: logger},
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	outpostcli.UninstallOnRequest(client, fixture.thisMachine, logger, stop)
	machine := removableMachine{t: t, server: server, fixture: fixture, log: log, finished: make(chan struct{}), logWhenTheServiceWasStopped: new(string)}
	fixture.onCall = func(call string) {
		if call == stopSystemdUnit {
			*machine.logWhenTheServiceWasStopped = log.String()
		}
	}
	go func() {
		defer close(machine.finished)
		_ = client.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-machine.finished
	})
	machine.waitUntilListed(cookies, `"connected":true`)
	answer := server.Send("DELETE", "/api/machines/1?uninstall=true", "", cookies...)
	if want := `{"uninstall_sent":true,"uninstall_acknowledged":true,"uninstall_command":"~/.customcode/outpost/outpost uninstall"}` + "\n"; answer.Status != 200 || answer.Body != want {
		t.Fatalf("removing the Machine answered %d %s; want 200 %s", answer.Status, answer.Body, want)
	}
	return machine
}

func (machine removableMachine) waitUntilListed(cookies []*http.Cookie, fragment string) {
	machine.t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for !strings.Contains(machine.server.Send("GET", "/api/machines", "", cookies...).Body, fragment) {
		if time.Now().After(deadline) {
			machine.t.Fatalf("the Machine list never held %s", fragment)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (machine removableMachine) waitUntilTheOutpostStopped() {
	machine.t.Helper()
	select {
	case <-machine.finished:
	case <-time.After(testWaitSeconds * time.Second):
		machine.t.Fatalf("the Outpost kept running after the uninstall message; its log:\n%s", machine.log)
	}
}

func TestAnUninstallMessageRemovesTheOutpostFromTheMachineAndEndsIt(t *testing.T) {
	machine := connectRemovableMachine(t, "linux")

	machine.waitUntilTheOutpostStopped()

	machine.fixture.assertGone(t, unitInHome, ".customcode/outpost", ".customcode/claude/CLAUDE.md", ".customcode/pi/AGENTS.md", ".gemini/config.pre-customcode")
	machine.fixture.assertContent(t, ".customcode/claude/.credentials.json", "claude login\n")
	machine.fixture.assertContent(t, ".gemini/config/AGENTS.md", "from before customcode\n")
	machine.fixture.assertContent(t, projectFileInHome, "package main\n")
	if calls := machine.fixture.calls; len(calls) == 0 || calls[len(calls)-1] != stopSystemdUnit {
		t.Errorf("service manager calls = %q, want them to end with %q", calls, stopSystemdUnit)
	}
}

func TestWhatAnUninstallMessageRemovedIsLoggedBeforeTheStopThatKillsTheOutpost(t *testing.T) {
	machine := connectRemovableMachine(t, "linux")

	machine.waitUntilTheOutpostStopped()

	for _, wanted := range []string{
		"uninstall requested by the server",
		"Removed ~/.customcode/outpost with the Outpost and its credential.",
		"Removed the systemd user service customcode-outpost.service; stopping it now. Lingering stays as it is.",
	} {
		if logged := *machine.logWhenTheServiceWasStopped; !strings.Contains(logged, wanted) {
			t.Errorf("the log lacked %q when the service was stopped:\n%s", wanted, logged)
		}
	}
}

func TestAnOutpostWithoutASupervisorEndsItselfAfterAnUninstallMessage(t *testing.T) {
	machine := connectRemovableMachine(t, "freebsd")

	machine.waitUntilTheOutpostStopped()

	machine.fixture.assertGone(t, ".customcode/outpost")
	if slices.Contains(machine.fixture.calls, stopSystemdUnit) {
		t.Errorf("service manager calls = %q, want no stop without a supervisor", machine.fixture.calls)
	}
}
