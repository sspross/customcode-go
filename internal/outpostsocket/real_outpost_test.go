package outpostsocket_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
)

const supersededRedialDelay = 30 * time.Second

type realOutpost struct {
	client *outpost.Client
	sleeps chan time.Duration
}

func (s stack) realOutpost(machine fakeoutpost.Machine, terminals ...wire.HelloTerminal) realOutpost {
	s.T.Helper()
	sleeps := make(chan time.Duration, 16)
	client, err := outpost.New(outpost.Config{Endpoints: []string{s.Endpoint}, Credential: machine.Credential}, outpost.Options{
		Hostname:  machine.Name,
		Terminals: func() wire.HelloTerminals { return terminals },
		Sleep: func(ctx context.Context, delay time.Duration) error {
			sleeps <- delay
			<-ctx.Done()
			return ctx.Err()
		},
	})
	if err != nil {
		s.T.Fatal(err)
	}
	return realOutpost{client: client, sleeps: sleeps}
}

func (s stack) run(real realOutpost) {
	s.T.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = real.client.Run(ctx)
	}()
	s.T.Cleanup(func() {
		cancel()
		<-finished
	})
}

func TestTheRealOutpostConnectsAnswersPingsAndExchangesMessages(t *testing.T) {
	stack := newStack(t, outposthub.Timing{PingInterval: quickPingInterval})
	machine := stack.Enroll("laptop")
	var announced recorded[wire.HelloTerminals]
	stack.hub.OnConnect(func(_ context.Context, _ *outposthub.Connection, hello wire.Hello) { announced.add(hello.Terminals) })
	var exits recorded[wire.Exit]
	outposthub.Handle(stack.hub, func(_ context.Context, connection *outposthub.Connection, exit wire.Exit) error {
		exits.add(exit)
		return connection.Send(wire.Kill{TerminalID: exit.TerminalID})
	})
	real := stack.realOutpost(machine, wire.HelloTerminal{TerminalID: 7, Alive: true})
	var kills recorded[wire.Message]
	real.client.Handle(wire.Kill{}.Type(), func(_ context.Context, _ *outpost.Session, message wire.Message) error {
		kills.add(message)
		return nil
	})
	real.client.OnConnect(func(ctx context.Context, session *outpost.Session) {
		_ = session.Send(ctx, wire.Exit{TerminalID: 7})
	})

	stack.run(real)

	stack.WaitUntil("the server's answer reached the Outpost", func() bool { return len(kills.all()) == 1 })
	if got := kills.all(); !reflect.DeepEqual(got, []wire.Message{wire.Kill{TerminalID: 7}}) {
		t.Fatalf("the Outpost handled %#v; want the kill of terminal 7", got)
	}
	if got := exits.all(); !reflect.DeepEqual(got, []wire.Exit{{TerminalID: 7}}) {
		t.Fatalf("the server handled %#v; want the exit of terminal 7", got)
	}
	if got := announced.all(); !reflect.DeepEqual(got, []wire.HelloTerminals{{{TerminalID: 7, Alive: true}}}) {
		t.Fatalf("the hello announced %+v; want terminal 7 alive", got)
	}
	if got := real.client.ActiveEndpoint(); got != stack.Endpoint {
		t.Fatalf("active endpoint = %q; want %q", got, stack.Endpoint)
	}
	stack.WaitUntil("the Machine list carries an RTT", func() bool { return stack.listedMachine(machine.ID).RttMs != nil })
	time.Sleep(6 * quickPingInterval)
	if listed := stack.listedMachine(machine.ID); !listed.Connected || listed.LastSeenAt == nil {
		t.Fatalf("connected = %v, last_seen_at = %v; want a connected Machine that was seen", listed.Connected, listed.LastSeenAt)
	}
}

func TestTheRealOutpostBacksOffForHalfAMinuteWhenSuperseded(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	real := stack.realOutpost(machine)
	stack.run(real)
	stack.WaitUntil("the Machine reads connected", func() bool { return stack.listedMachine(machine.ID).Connected })

	stack.Connect(machine)

	select {
	case delay := <-real.sleeps:
		if delay != supersededRedialDelay {
			t.Fatalf("the superseded Outpost redials after %s; want %s", delay, supersededRedialDelay)
		}
	case <-time.After(waittest.DefaultWait):
		t.Fatal("the superseded Outpost never backed off")
	}
	if !stack.listedMachine(machine.ID).Connected {
		t.Fatal("the Machine reads disconnected after the takeover")
	}
}

func TestTheRealOutpostIsRefusedWithAnUnknownCredential(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.Enroll("laptop")
	real := stack.realOutpost(fakeoutpost.Machine{Name: "laptop", Credential: "not-the-credential-of-any-machine"})

	stack.run(real)

	select {
	case <-real.sleeps:
	case <-time.After(waittest.DefaultWait):
		t.Fatal("the refused Outpost never gave up its dial cycle")
	}
	if stack.listedMachine(machine.ID).Connected {
		t.Fatal("the Machine reads connected")
	}
}
