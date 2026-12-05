package outpostsocket_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

func TestHelloOKIsTheFirstFrameAndCarriesTheServerVersionAndTheEndpointList(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	outpost := fakeoutpost.Dial(t, stack.Endpoint)

	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: "laptop"})

	want := wire.HelloOK{MachineID: 1, Name: "laptop", ServerVersion: "1.4.0-rc.1", Endpoints: []string{"https://customcode.example.com"}}
	if first := outpost.Next(); !reflect.DeepEqual(first, want) {
		t.Fatalf("first frame = %#v; want %#v", first, want)
	}
}

func TestAnAcceptedHelloMarksTheMachineConnectedAndStampsLastSeen(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	if listed := stack.listedMachine(machine.ID); listed.Connected || listed.LastSeenAt != nil {
		t.Fatalf("before the hello: connected = %v, last_seen_at = %v; want false and none", listed.Connected, listed.LastSeenAt)
	}
	connectedAfter := time.Now().Add(-time.Second)

	stack.Connect(machine)

	listed := stack.listedMachine(machine.ID)
	if !listed.Connected || listed.RttMs != nil {
		t.Fatalf("after the hello: connected = %v, rtt_ms = %v; want true and no RTT before a pong", listed.Connected, listed.RttMs)
	}
	if listed.LastSeenAt == nil || listed.LastSeenAt.Before(connectedAfter) {
		t.Fatalf("last_seen_at = %v; want the moment of the hello", listed.LastSeenAt)
	}
	polled, isPolled := stack.polledMachines()["1"]
	if !isPolled || !polled.Connected || polled.RttMs != nil {
		t.Fatalf("status poll machine 1 = %+v (present %v); want connected without RTT", polled, isPolled)
	}
}

func TestAMachineWithoutAnOutpostReadsDisconnectedInTheStatusPoll(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	stack.Enroll("server")

	polled, isPolled := stack.polledMachines()["1"]

	if !isPolled || polled.Connected || polled.RttMs != nil || polled.Outpost != (api.OutpostOut{State: "unknown"}) || polled.Tools != nil {
		t.Fatalf("status poll machine 1 = %+v (present %v); want a disconnected Machine", polled, isPolled)
	}
}

func TestARefusedHandshakeIsClosed4401(t *testing.T) {
	refusedFirstFrames := map[string]func(outpost *fakeoutpost.Outpost){
		"unknown credential": func(outpost *fakeoutpost.Outpost) {
			outpost.Send(wire.Hello{Credential: "not-the-credential-of-any-machine", Hostname: "laptop"})
		},
		"empty credential": func(outpost *fakeoutpost.Outpost) { outpost.SendText(helloWithoutSecrets) },
		"non-hello first frame": func(outpost *fakeoutpost.Outpost) {
			outpost.Send(wire.SpawnResult{TerminalID: 7, OK: true})
		},
		"hello that is not JSON": func(outpost *fakeoutpost.Outpost) { outpost.SendText(malformedFrame) },
		"binary first frame":     func(outpost *fakeoutpost.Outpost) { outpost.SendFrame(7, []byte("ls\n")) },
	}
	for name, sendFirstFrame := range refusedFirstFrames {
		t.Run(name, func(t *testing.T) {
			stack := newStack(t, outposthub.Timing{})
			machine := stack.Enroll("laptop")
			outpost := fakeoutpost.Dial(t, stack.Endpoint)

			sendFirstFrame(outpost)

			if code := outpost.CloseCode(); code != closeUnauthorized {
				t.Fatalf("close code = %d; want 4401", code)
			}
			if stack.listedMachine(machine.ID).Connected {
				t.Fatal("the Machine reads connected after a refused handshake")
			}
		})
	}
}

func TestSilencePastTheHelloDeadlineIsClosed4401(t *testing.T) {
	stack := newStack(t, outposthub.Timing{HelloDeadline: quickHelloDeadline})
	dialedAt := time.Now()

	outpost := fakeoutpost.Dial(t, stack.Endpoint)

	if code := outpost.CloseCode(); code != closeUnauthorized {
		t.Fatalf("close code = %d; want 4401", code)
	}
	if waited := time.Since(dialedAt); waited < quickHelloDeadline {
		t.Fatalf("closed after %s; want the deadline of %s to pass first", waited, quickHelloDeadline)
	}
}

func TestAHelloAfterTheCloseOfARefusedOneIsNotProcessed(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	outpost := fakeoutpost.Dial(t, stack.Endpoint)

	outpost.Send(wire.SpawnResult{TerminalID: 7, OK: true})
	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: "laptop"})

	if code := outpost.CloseCode(); code != closeUnauthorized {
		t.Fatalf("close code = %d; want 4401", code)
	}
	if stack.listedMachine(machine.ID).Connected {
		t.Fatal("a hello sent after a refused first frame connected the Machine")
	}
}

func TestASecondSocketOfTheSameMachineClosesTheFirstWith4409(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	first := stack.Connect(machine)

	second := stack.Connect(machine)

	if code := first.CloseCode(); code != closeSuperseded {
		t.Fatalf("close code of the first socket = %d; want 4409", code)
	}
	if !stack.listedMachine(machine.ID).Connected {
		t.Fatal("the Machine reads disconnected after the takeover")
	}
	connection, connected := stack.hub.Connection(machine.ID)
	if !connected {
		t.Fatal("the hub holds no connection after the takeover")
	}
	if err := connection.Send(wire.Kill{TerminalID: 7}); err != nil {
		t.Fatal(err)
	}
	if got := second.Next(); got != (wire.Kill{TerminalID: 7}) {
		t.Fatalf("the second socket received %#v; want the kill sent to the Machine", got)
	}
}

func TestSocketsOfDifferentMachinesDoNotSupersedeEachOther(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	laptop, vm := stack.Enroll("laptop"), stack.Enroll("vm")

	stack.Connect(laptop)
	stack.Connect(vm)

	if !stack.listedMachine(laptop.ID).Connected || !stack.listedMachine(vm.ID).Connected {
		t.Fatal("want both Machines connected")
	}
}

func TestAFrameFromASupersededConnectionIsDropped(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	var handled recorded[uint32]
	var frames recorded[string]
	firstEntered, releaseFirst := make(chan struct{}), make(chan struct{})
	outposthub.Handle(stack.hub, func(_ context.Context, _ *outposthub.Connection, result wire.SpawnResult) error {
		handled.add(result.TerminalID)
		if result.TerminalID == 1 {
			close(firstEntered)
			<-releaseFirst
		}
		return nil
	})
	stack.hub.HandleFrames(func(_ context.Context, _ *outposthub.Connection, _ uint32, payload []byte) error {
		frames.add(string(payload))
		return nil
	})
	first := stack.Connect(machine)
	first.Send(wire.SpawnResult{TerminalID: 1, OK: true})
	<-firstEntered
	first.SendFrame(7, []byte("late output"))
	first.Send(wire.SpawnResult{TerminalID: 2, OK: true})

	second := stack.Connect(machine)
	close(releaseFirst)

	if code := first.CloseCode(); code != closeSuperseded {
		t.Fatalf("close code of the first socket = %d; want 4409", code)
	}
	second.SendFrame(7, []byte("live output"))
	second.Send(wire.SpawnResult{TerminalID: 3, OK: true})
	stack.WaitUntil("the current connection's message is handled", func() bool { return slices.Contains(handled.all(), 3) })
	if got := handled.all(); !reflect.DeepEqual(got, []uint32{1, 3}) {
		t.Fatalf("handled spawn results of terminals %v; want [1 3]", got)
	}
	if got := frames.all(); !reflect.DeepEqual(got, []string{"live output"}) {
		t.Fatalf("handled binary frames %q; want only the current connection's", got)
	}
}

func TestRTTIsMeasuredFromThePongs(t *testing.T) {
	stack := newStack(t, outposthub.Timing{PingInterval: quickPingInterval})
	machine := stack.Enroll("laptop")

	stack.Connect(machine)

	stack.WaitUntil("the Machine list carries an RTT", func() bool { return stack.listedMachine(machine.ID).RttMs != nil })
	listed := stack.listedMachine(machine.ID)
	if !listed.Connected || *listed.RttMs < 0 || *listed.RttMs > plausibleRTTMilliseconds {
		t.Fatalf("connected = %v, rtt_ms = %v; want a connected Machine with a plausible RTT", listed.Connected, *listed.RttMs)
	}
	polled := stack.polledMachines()["1"]
	if !polled.Connected || polled.RttMs == nil {
		t.Fatalf("status poll machine 1 = %+v; want connected with an RTT", polled)
	}
}

func TestAnOutpostThatAnswersItsPingsStaysConnected(t *testing.T) {
	stack := newStack(t, outposthub.Timing{PingInterval: quickPingInterval})
	machine := stack.Enroll("laptop")
	stack.Connect(machine)

	time.Sleep(6 * quickPingInterval)

	if !stack.listedMachine(machine.ID).Connected {
		t.Fatal("an Outpost that answers every ping was disconnected")
	}
}

func TestTwoMissedPongsDisconnect(t *testing.T) {
	stack := newStack(t, outposthub.Timing{PingInterval: quickPingInterval})
	machine := stack.Enroll("laptop")
	var disconnected recorded[int]
	stack.hub.OnDisconnect(func(connection *outposthub.Connection) { disconnected.add(connection.MachineID()) })
	outpost := fakeoutpost.Dial(t, stack.Endpoint)
	outpost.IgnorePings()
	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: "laptop"})
	outpost.Next()
	connectedAt := time.Now()

	outpost.CloseCode()

	if lasted := time.Since(connectedAt); lasted < 2*quickPingInterval {
		t.Fatalf("disconnected after %s; want two pings of %s to go unanswered first", lasted, quickPingInterval)
	}
	stack.WaitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })
	if got := disconnected.all(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("disconnect hooks ran for machines %v; want [1]", got)
	}
}

func TestMalformedControlJSONClosesTheConnection(t *testing.T) {
	for name, frame := range map[string]string{"cut-off JSON": malformedFrame, "JSON that is no object": nonObjectFrame} {
		t.Run(name, func(t *testing.T) {
			stack := newStack(t, outposthub.Timing{})
			machine := stack.Enroll("laptop")
			outpost := stack.Connect(machine)

			outpost.SendText(frame)

			if code := outpost.CloseCode(); code != unsupportedData {
				t.Fatalf("close code = %d; want 1003", code)
			}
			stack.WaitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })
		})
	}
}

func TestTheConnectionSurvivesWhatAHandlerCannotUse(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	var handled recorded[uint32]
	outposthub.Handle(stack.hub, func(_ context.Context, _ *outposthub.Connection, result wire.SpawnResult) error {
		handled.add(result.TerminalID)
		switch result.TerminalID {
		case 1:
			return errors.New("this handler fails")
		case 2:
			panic("this handler panics")
		}
		return nil
	})
	outpost := stack.Connect(machine)

	outpost.SendText(unknownTypeFrame)
	outpost.SendText(misfitSpawnResult)
	outpost.SendBinary([]byte{0, 0})
	outpost.Send(wire.AttachDone{TerminalID: 7})
	outpost.Send(wire.SpawnResult{TerminalID: 1, OK: true})
	outpost.Send(wire.SpawnResult{TerminalID: 2, OK: true})
	outpost.Send(wire.SpawnResult{TerminalID: 3, OK: true})

	stack.WaitUntil("the last message is handled", func() bool { return len(handled.all()) == 3 })
	if got := handled.all(); !reflect.DeepEqual(got, []uint32{1, 2, 3}) {
		t.Fatalf("handled spawn results of terminals %v; want [1 2 3] in order", got)
	}
	if !stack.listedMachine(machine.ID).Connected {
		t.Fatal("the Machine reads disconnected")
	}
}

func TestARegisteredHandlerGetsTheMessageAndTheMachineItCameFrom(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	stack.Enroll("laptop")
	vm := stack.Enroll("vm")
	type exitOfMachine struct {
		machineID   int
		machineName string
		exit        wire.Exit
	}
	var exits recorded[exitOfMachine]
	outposthub.Handle(stack.hub, func(_ context.Context, connection *outposthub.Connection, exit wire.Exit) error {
		exits.add(exitOfMachine{machineID: connection.MachineID(), machineName: connection.MachineName(), exit: exit})
		return connection.Send(wire.Kill{TerminalID: exit.TerminalID})
	})
	outpost := stack.Connect(vm)

	outpost.Send(wire.Exit{TerminalID: 7})

	if got := outpost.Next(); got != (wire.Kill{TerminalID: 7}) {
		t.Fatalf("the handler's answer arrived as %#v; want the kill of terminal 7", got)
	}
	want := []exitOfMachine{{machineID: 2, machineName: "vm", exit: wire.Exit{TerminalID: 7}}}
	if got := exits.all(); !reflect.DeepEqual(got, want) {
		t.Fatalf("handled %+v; want %+v", got, want)
	}
}

func TestBinaryFramesReachTheFrameHandlerAndTheOutpostInOrderWithControl(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	stack.hub.HandleFrames(func(_ context.Context, connection *outposthub.Connection, terminalID uint32, payload []byte) error {
		return connection.SendFrame(terminalID+1, append([]byte("echo "), payload...))
	})
	outpost := stack.Connect(machine)

	outpost.SendFrame(7, []byte("ls\n"))

	frame := outpost.NextFrame()
	if frame.TerminalID != 8 || string(frame.Payload) != "echo ls\n" {
		t.Fatalf("frame = terminal %d %q; want terminal 8 %q", frame.TerminalID, frame.Payload, "echo ls\n")
	}
}

func TestATypeTakesOneHandler(t *testing.T) {
	hub := outposthub.New()
	handler := func(context.Context, *outposthub.Connection, wire.Exit) error { return nil }
	outposthub.Handle(hub, handler)
	defer func() {
		want := `outposthub: control type "exit" already has a handler`
		if got := recover(); got != want {
			t.Fatalf("second registration panicked with %v; want %q", got, want)
		}
	}()

	outposthub.Handle(hub, handler)
}

func TestConnectAndDisconnectHooksSeeTheHelloAndTheMachine(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	var connects recorded[wire.HelloTerminals]
	var disconnects recorded[int]
	stack.hub.OnConnect(func(_ context.Context, connection *outposthub.Connection, hello wire.Hello) {
		connects.add(hello.Terminals)
		_ = connection.Send(wire.Attach{TerminalID: hello.Terminals[0].TerminalID})
	})
	stack.hub.OnDisconnect(func(connection *outposthub.Connection) { disconnects.add(connection.MachineID()) })
	announced := wire.HelloTerminal{TerminalID: 7, Alive: true}

	outpost := fakeoutpost.Connect(t, stack.Endpoint, machine, announced)

	if got := outpost.Next(); got != (wire.Attach{TerminalID: 7}) {
		t.Fatalf("after hello_ok the Outpost received %#v; want the hook's attach", got)
	}
	if got := connects.all(); !reflect.DeepEqual(got, []wire.HelloTerminals{{announced}}) {
		t.Fatalf("connect hooks saw %+v; want the announced terminal", got)
	}
	outpost.Disconnect()
	stack.WaitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })
	stack.WaitUntil("the disconnect hook ran", func() bool { return len(disconnects.all()) == 1 })
	connection, connected := stack.hub.Connection(machine.ID)
	if connected || connection != nil {
		t.Fatal("the hub still holds the connection")
	}
}

func TestASupersededConnectionRunsNoDisconnectHook(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	var disconnects recorded[int]
	stack.hub.OnDisconnect(func(connection *outposthub.Connection) { disconnects.add(connection.MachineID()) })
	first := stack.Connect(machine)

	second := stack.Connect(machine)

	first.CloseCode()
	second.Disconnect()
	stack.WaitUntil("the disconnect hook ran", func() bool { return len(disconnects.all()) > 0 })
	time.Sleep(quietPeriod)
	if got := disconnects.all(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("disconnect hooks ran for %v; want once, for the connection that was current", got)
	}
}

func TestSendingToAnEndedConnectionReportsIt(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	outpost := stack.Connect(machine)
	connection, _ := stack.hub.Connection(machine.ID)

	outpost.Disconnect()

	stack.WaitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })
	if err := connection.Send(wire.Kill{TerminalID: 7}); !errors.Is(err, outposthub.ErrDisconnected) {
		t.Fatalf("Send = %v; want ErrDisconnected", err)
	}
	if err := connection.SendFrame(7, []byte("ls\n")); !errors.Is(err, outposthub.ErrDisconnected) {
		t.Fatalf("SendFrame = %v; want ErrDisconnected", err)
	}
}
