package terminalsocket_test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	appliedHash         = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	activeEndpoint      = "__ACTIVE_ENDPOINT__"
	piDidNotLand        = "This Machine's Config Dir did not land. Pi: [Errno 28] No space left on device"
	notYetApplied       = "This Machine has not reported an applied Config Dir yet."
	refusedOverPi       = `{"type":"spawn_error","error":"` + piDidNotLand + `"}`
	claudeConfigDir     = "~/.customcode/claude"
	hexCharactersOfAMAC = 64
)

func applied() wire.ConfigState { return wire.ConfigState{Hash: new(appliedHash)} }

func everyConfigDirApplied() wire.ConfigStates {
	return wire.ConfigStates{"claude": applied(), "pi": applied(), "opencode": applied(), "codex": applied(), "antigravity": applied()}
}

func claudeAppliedAndPiFailed() wire.ConfigStates {
	return wire.ConfigStates{"claude": applied(), "pi": {Error: new("[Errno 28] No space left on device")}}
}

func (s stack) connectReporting(machine fakeoutpost.Machine, config wire.ConfigStates, terminals ...wire.HelloTerminal) *fakeoutpost.Outpost {
	s.t.Helper()
	return fakeoutpost.ConnectReporting(s.t, s.endpoint, machine, config, terminals...)
}

func (s stack) report(outpost *fakeoutpost.Outpost, machine fakeoutpost.Machine, tools wire.Tools) {
	s.t.Helper()
	outpost.Send(tools)
	outpost.Send(wire.Pong{})
	s.waitUntilItsPongWasHandled(machine)
}

func (s stack) terminalRefusal(sessionID int) string {
	s.t.Helper()
	var refused struct {
		Detail string `json:"detail"`
	}
	s.post(http.StatusConflict, fmt.Sprintf("/api/sessions/%d/terminals", sessionID), "", &refused)
	return refused.Detail
}

func nextSpawn(t *testing.T, outpost *fakeoutpost.Outpost) wire.Spawn {
	t.Helper()
	spawn, isSpawn := outpost.Next().(wire.Spawn)
	if !isSpawn {
		t.Fatalf("the Outpost got %#v; want a spawn", spawn)
	}
	return spawn
}

func stackWithTokens(t *testing.T) (stack, *terminaltoken.Index) {
	t.Helper()
	tokens := terminaltoken.NewIndex()
	server := apitest.NewServerWith(t, func(dependencies *httpserver.Dependencies) { dependencies.TerminalTokens = tokens })
	return stackOver(t, server), tokens
}

func (s stack) restarted() (stack, *terminaltoken.Index) {
	s.t.Helper()
	tokens := terminaltoken.NewIndex()
	handler, err := httpserver.NewHandler(httpserver.Dependencies{
		Store: s.server.Store, URL: apitest.ServerURL, Config: s.server.Config, TerminalTokens: tokens,
	})
	if err != nil {
		s.t.Fatalf("build the handler of the restarted server: %v", err)
	}
	restarted := stackOver(s.t, apitest.Server{Store: s.server.Store, Config: s.server.Config, Handler: handler})
	restarted.cookies = s.cookies
	return restarted, tokens
}

func TestAMachineWithOneFailedApplyTakesNoNewTerminalAndNamesTheOutpostsError(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, claudeAppliedAndPiFailed())

	if detail := stack.terminalRefusal(place.sessionID); detail != piDidNotLand {
		t.Fatalf("refusal = %q; want %q", detail, piDidNotLand)
	}

	viewer := stack.view(place.terminalID)
	viewer.expectControl(refusedOverPi)
	stack.view(place.terminalID).expectControl(refusedOverPi)
	outpost.ExpectNothing()
}

func TestAMachineWhoseAppliesAllLandedOpensAShellWithoutAnyHarnessCLI(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, everyConfigDirApplied())
	stack.report(outpost, place.machine, wire.Tools{Config: everyConfigDirApplied()})

	terminalID := stack.newTerminal(place.sessionID)
	viewer := stack.view(terminalID)
	spawn := nextSpawn(t, outpost)
	outpost.Send(wire.SpawnResult{TerminalID: uint32(terminalID), OK: true})
	outpost.SendFrame(uint32(terminalID), []byte("$ "))

	viewer.expectOutput("$ ")
	if spawn.TerminalID != uint32(terminalID) || spawn.Env["TERM"] != "xterm-256color" {
		t.Fatalf("spawn = %#v; want a shell for terminal %d", spawn, terminalID)
	}
}

func TestAMachineThatAppliedNothingYetTakesNoNewTerminalUntilItsAppliesLand(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": {}, "pi": applied()})

	if detail := stack.terminalRefusal(place.sessionID); !strings.HasPrefix(detail, notYetApplied) {
		t.Fatalf("refusal = %q; want it to start with %q", detail, notYetApplied)
	}
	waiting := stack.view(place.terminalID)
	waiting.expectControl(`{"type":"spawn_error","error":"` + stack.terminalRefusal(place.sessionID) + `"}`)

	stack.report(outpost, place.machine, wire.Tools{Config: everyConfigDirApplied()})

	stack.newTerminal(place.sessionID)
	stack.view(place.terminalID)
	if spawn := nextSpawn(t, outpost); spawn.TerminalID != uint32(place.terminalID) {
		t.Fatalf("spawn = %#v; want the Terminal refused before", spawn)
	}
}

func TestADisconnectedMachineRefusesNoNewTerminal(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.connectReporting(place.machine, claudeAppliedAndPiFailed()).Disconnect()
	stack.waitUntilMachine(place.machine, "is disconnected", func(listed listedMachine) bool { return !listed.Connected })

	stack.newTerminal(place.sessionID)
}

func TestOnlyAnAppliedHarnessIsPointedAtItsConfigDir(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})

	stack.view(place.terminalID)
	environment := nextSpawn(t, outpost).Env

	token := environment["CUSTOMCODE_TERMINAL_ID"]
	want := map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"TERM":                             "xterm-256color",
		"CLAUDE_CONFIG_DIR":                claudeConfigDir,
		"CUSTOMCODE_TERMINAL_ID":           token,
		"CUSTOMCODE_URL":                   activeEndpoint,
	}
	if !reflect.DeepEqual(environment, want) || len(token) != hexCharactersOfAMAC {
		t.Fatalf("environment = %v; want %v with a %d character token", environment, want, hexCharactersOfAMAC)
	}
}

func TestATerminalWaitingForItsMachineIsSpawnedWithWhatTheReturningOutpostReports(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	stack.view(place.terminalID).expectControl(unreachable)

	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})

	if environment := nextSpawn(t, outpost).Env; environment["CLAUDE_CONFIG_DIR"] != claudeConfigDir {
		t.Fatalf("environment = %v; want Claude Code pointed at its Config Dir", environment)
	}
}

func TestAShellRunningOnAMachineThatTurnsUnfitIsLeftAloneAndItsRespawnIsRefused(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, viewer := stack.started(place)
	terminalID := uint32(place.terminalID)

	stack.report(outpost, place.machine, wire.Tools{Config: claudeAppliedAndPiFailed()})
	viewer.say(`{"type":"respawn"}`)
	outpost.SendFrame(terminalID, []byte("still here\r\n"))

	viewer.expectOutput("still here\r\n")
	exitCode := 0
	outpost.Send(wire.Exit{TerminalID: terminalID, ExitCode: &exitCode})
	viewer.expectControl(exitedWithZero)
	viewer.say(`{"type":"respawn"}`)
	viewer.expectControl(refusedOverPi)
	outpost.ExpectNothing()
}

func TestTheTokenInAShellsEnvironmentResolvesToItsTerminalUntilTheTerminalIsDeleted(t *testing.T) {
	stack, tokens := stackWithTokens(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})
	stack.view(place.terminalID)
	token := nextSpawn(t, outpost).Env["CUSTOMCODE_TERMINAL_ID"]

	if terminalID, found := tokens.Resolve(token); !found || terminalID != place.terminalID {
		t.Fatalf("Resolve = %d, %v; want terminal %d", terminalID, found, place.terminalID)
	}
	if minted, err := terminaltoken.Of(context.Background(), stack.server.Store, place.terminalID); err != nil || minted != token {
		t.Fatalf("the shell got %q; the server mints %q (%v)", token, minted, err)
	}

	stack.remove(fmt.Sprintf("/api/terminals/%d", place.terminalID))

	if _, found := tokens.Resolve(token); found {
		t.Fatal("the token of a deleted Terminal still resolves")
	}
}

func TestAShellIsRequestedOnlyAfterItsTokenResolves(t *testing.T) {
	stack, tokens := stackWithTokens(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})
	registering, resolvedWhileRegistering := make(chan struct{}), make(chan struct{})
	tokens.OnReset(func(int) {
		close(registering)
		<-resolvedWhileRegistering
	})

	stack.silentViewer(place.terminalID)
	<-registering
	outpost.ExpectNothing()
	close(resolvedWhileRegistering)

	token := nextSpawn(t, outpost).Env["CUSTOMCODE_TERMINAL_ID"]
	if terminalID, found := tokens.Resolve(token); !found || terminalID != place.terminalID {
		t.Fatalf("Resolve = %d, %v; want terminal %d", terminalID, found, place.terminalID)
	}
}

func TestDeletingAProjectRetiresTheTokensOfItsTerminals(t *testing.T) {
	stack, tokens := stackWithTokens(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})
	stack.view(place.terminalID)
	token := nextSpawn(t, outpost).Env["CUSTOMCODE_TERMINAL_ID"]

	stack.remove(fmt.Sprintf("/api/projects/%d", place.projectID))

	if _, found := tokens.Resolve(token); found {
		t.Fatal("the token of a Terminal whose Project is deleted still resolves")
	}
}

func TestATokenResolvesAgainAfterAServerRestartOnceItsOutpostReconnects(t *testing.T) {
	stack, _ := stackWithTokens(t)
	place := stack.workplace()
	outpost := stack.connectReporting(place.machine, wire.ConfigStates{"claude": applied()})
	stack.view(place.terminalID)
	token := nextSpawn(t, outpost).Env["CUSTOMCODE_TERMINAL_ID"]
	outpost.Disconnect()

	restarted, tokens := stack.restarted()

	if _, found := tokens.Resolve(token); found {
		t.Fatal("the token resolves before any Outpost announced its Terminal")
	}
	terminalID := uint32(place.terminalID)
	returned := restarted.connectReporting(place.machine, wire.ConfigStates{"claude": applied()},
		wire.HelloTerminal{TerminalID: terminalID, Alive: true})
	expectMessage(t, returned, wire.Attach{TerminalID: terminalID})

	if resolved, found := tokens.Resolve(token); !found || resolved != place.terminalID {
		t.Fatalf("Resolve after the reconnect = %d, %v; want terminal %d", resolved, found, place.terminalID)
	}
}
