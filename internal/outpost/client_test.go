package outpost_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
)

func TestFirstEndpointRefusedSecondWinsAndBecomesTheActiveEndpoint(t *testing.T) {
	connected := make(chan struct{}, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"ping","ts":1}`)
		connection.readText()
		connected <- struct{}{}
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{refusedEndpoint(t), server.URL}, outpost.Options{})
	if client.ActiveEndpoint() != "" {
		t.Fatalf("active endpoint before any dial: %q", client.ActiveEndpoint())
	}
	runInBackground(t, client)

	receive(t, connected, "the second endpoint to serve")
	if client.ActiveEndpoint() != server.URL {
		t.Fatalf("active endpoint %q, want %q", client.ActiveEndpoint(), server.URL)
	}
}

func TestHelloCarriesTheCredentialTheHostnameAnEmptyTerminalListAndTheBuild(t *testing.T) {
	hellos := make(chan string, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		hellos <- string(connection.HelloFrame)
		connection.waitUntilClosed()
	})
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Version:      "1.4.0-rc.1",
		BinarySHA256: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
	}))

	want := `{"type":"hello","credential":"secret-credential","hostname":"laptop","terminals":[],"version":"1.4.0-rc.1",` +
		`"os":"` + runtime.GOOS + `","arch":"` + runtime.GOARCH + `","sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"}`
	if got := receive(t, hellos, "the hello"); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestHelloCarriesTheVersionOfTheBinaryWhenNoneIsGiven(t *testing.T) {
	before := version.Version
	version.Version = "1.5.0"
	t.Cleanup(func() { version.Version = before })
	hellos := make(chan wire.Hello, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		hellos <- connection.Hello
		connection.waitUntilClosed()
	})
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{}))

	if got := receive(t, hellos, "the hello"); got.Version != "1.5.0" || got.SHA256 != "" {
		t.Fatalf("version = %q, sha256 = %q; want 1.5.0 and no hash", got.Version, got.SHA256)
	}
}

func TestFileSHA256IsTheHexDigestOfTheFileContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outpost")
	if err := os.WriteFile(path, []byte("test"), 0o700); err != nil {
		t.Fatal(err)
	}

	digest, err := outpost.FileSHA256(path)

	if err != nil || digest != "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" {
		t.Fatalf("FileSHA256 = %q, %v; want the digest of the four bytes", digest, err)
	}
}

func TestFileSHA256OfAMissingFileIsAnError(t *testing.T) {
	if digest, err := outpost.FileSHA256(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatalf("FileSHA256 = %q without an error", digest)
	}
}

func TestHelloAnnouncesTheTerminalsTheOwnerReports(t *testing.T) {
	hellos := make(chan wire.Hello, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		hellos <- connection.Hello
		connection.waitUntilClosed()
	})
	exitCode := 3
	announced := wire.HelloTerminals{{TerminalID: 11, Alive: true}, {TerminalID: 12, Alive: false, ExitCode: &exitCode}}
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Terminals: func() wire.HelloTerminals { return announced },
	}))

	if got := receive(t, hellos, "the hello").Terminals; !reflect.DeepEqual(got, announced) {
		t.Fatalf("got %+v, want %+v", got, announced)
	}
}

func TestAnEndpointWithATrailingSlashIsDialedOnTheOutpostPath(t *testing.T) {
	connected := make(chan struct{}, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connected <- struct{}{}
		connection.waitUntilClosed()
	})
	runInBackground(t, newClient(t, []string{server.URL + "/"}, outpost.Options{}))

	receive(t, connected, "the connection")
}

func TestPingTSIsEchoedUntouched(t *testing.T) {
	pongs := make(chan string, 3)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"ping","ts":1733313600.123456789012}`)
		pongs <- connection.readText()
		connection.sendText(`{"type":"ping","ts":{"nested":[1,"two",null]}}`)
		pongs <- connection.readText()
		connection.sendText(`{"type":"ping","ts":"opaque"}`)
		pongs <- connection.readText()
		connection.waitUntilClosed()
	})
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{}))

	for _, want := range []string{
		`{"type":"pong","ts":1733313600.123456789012}`,
		`{"type":"pong","ts":{"nested":[1,"two",null]}}`,
		`{"type":"pong","ts":"opaque"}`,
	} {
		if got := receive(t, pongs, "a pong"); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

func TestAfterSupersededTheNextDialWaitsTheFixedDelay(t *testing.T) {
	var connectionCount atomic.Int32
	server := startStubServer(t, func(connection *stubConnection) {
		if connectionCount.Add(1) == 1 {
			connection.closeWith(wire.CloseSuperseded, supersededReason)
			return
		}
		connection.waitUntilClosed()
	})
	sleeps := newRecordedSleeps()
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Sleep:  sleeps.sleep,
		Jitter: func(_, _ time.Duration) time.Duration { return 123 * time.Millisecond },
	}))

	if got := sleeps.next(t); got != 30*time.Second {
		t.Fatalf("slept %v after a superseded close, want 30s", got)
	}
}

func TestAnOrdinaryCloseAfterServingRedialsWithTheInitialJitteredDelay(t *testing.T) {
	server := startStubServer(t, func(connection *stubConnection) {
		connection.closeWith(1000, "")
	})
	sleeps := newRecordedSleeps()
	var jitterBounds atomic.Value
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Sleep: sleeps.sleep,
		Jitter: func(low, high time.Duration) time.Duration {
			jitterBounds.Store([2]time.Duration{low, high})
			return 700 * time.Millisecond
		},
	}))

	if got := sleeps.next(t); got != 700*time.Millisecond {
		t.Fatalf("slept %v, want the jittered 700ms", got)
	}
	want := [2]time.Duration{500 * time.Millisecond, time.Second}
	if got := jitterBounds.Load(); got != want {
		t.Fatalf("jitter bounds %v, want %v", got, want)
	}
	sleeps.next(t)
	if got := jitterBounds.Load(); got != want {
		t.Fatalf("jitter bounds after a second served cycle %v, want %v", got, want)
	}
}

func TestFailedDialsBackOffFromOneSecondDoublingToThirtySeconds(t *testing.T) {
	sleeps := newRecordedSleeps()
	runInBackground(t, newClient(t, []string{refusedEndpoint(t)}, outpost.Options{
		Sleep:  sleeps.sleep,
		Jitter: upperBoundJitter,
	}))

	for index, wantSeconds := range []int{1, 2, 4, 8, 16, 30, 30} {
		if got := sleeps.next(t); got != time.Duration(wantSeconds)*time.Second {
			t.Fatalf("delay %d: got %v, want %ds", index, got, wantSeconds)
		}
	}
}

func TestAServedCycleResetsTheBackoff(t *testing.T) {
	var connectionCount atomic.Int32
	server := startRawStubServer(t, func(connection *stubConnection) {
		if connectionCount.Add(1) <= 2 {
			connection.sendText(`{"type":"pong","ts":1}`)
			return
		}
		connection.send(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.2.3"})
		connection.closeWith(1000, "")
	})
	sleeps := newRecordedSleeps()
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Sleep:  sleeps.sleep,
		Jitter: upperBoundJitter,
	}))

	for index, wantSeconds := range []int{1, 2, 1, 1} {
		if got := sleeps.next(t); got != time.Duration(wantSeconds)*time.Second {
			t.Fatalf("delay %d: got %v, want %ds", index, got, wantSeconds)
		}
	}
}

func TestAnEndpointThatAnswersTheHelloWithSomethingElseIsSkipped(t *testing.T) {
	wrong := startRawStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"spawn_result","terminal_id":1,"ok":true}`)
		connection.waitUntilClosed()
	})
	connected := make(chan struct{}, 1)
	right := startStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"ping","ts":1}`)
		connection.readText()
		connected <- struct{}{}
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{wrong.URL, right.URL}, outpost.Options{})
	runInBackground(t, client)

	receive(t, connected, "the second endpoint to serve")
	if client.ActiveEndpoint() != right.URL {
		t.Fatalf("active endpoint %q, want %q", client.ActiveEndpoint(), right.URL)
	}
}

func TestAHandlerErrorDoesNotEndTheConnection(t *testing.T) {
	pongs := make(chan string, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.send(wire.Kill{TerminalID: 4})
		connection.sendText(`{"type":"ping","ts":2}`)
		pongs <- connection.readText()
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	handled := make(chan wire.Message, 1)
	client.Handle("kill", func(_ context.Context, _ *outpost.Session, message wire.Message) error {
		handled <- message
		return errors.New("no such terminal")
	})
	runInBackground(t, client)

	if got := receive(t, handled, "the handler call"); got != (wire.Kill{TerminalID: 4}) {
		t.Fatalf("handler got %+v", got)
	}
	if got := receive(t, pongs, "the pong after the failed handler"); got != `{"type":"pong","ts":2}` {
		t.Fatalf("got %s", got)
	}
}

func TestAHandlerPanicDoesNotEndTheConnection(t *testing.T) {
	pongs := make(chan string, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.send(wire.Kill{TerminalID: 4})
		connection.sendText(`{"type":"ping","ts":2}`)
		pongs <- connection.readText()
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	client.Handle("kill", func(context.Context, *outpost.Session, wire.Message) error {
		panic("handler bug")
	})
	runInBackground(t, client)

	if got := receive(t, pongs, "the pong after the panicking handler"); got != `{"type":"pong","ts":2}` {
		t.Fatalf("got %s", got)
	}
}

func TestUnknownTypesIllFittingMessagesAndUnclaimedFramesAreIgnored(t *testing.T) {
	pongs := make(chan string, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"from_a_newer_server","anything":[1,2]}`)
		connection.sendText(`{"no_type":true}`)
		connection.sendText(`{"type":"kill","terminal_id":"not a number"}`)
		connection.send(wire.Resize{TerminalID: 1, Cols: 80, Rows: 24})
		connection.sendBinary([]byte{0, 1})
		connection.sendBinary(wire.EncodeFrame(99, []byte("stdin for nobody")))
		connection.sendText(`{"type":"ping","ts":3}`)
		pongs <- connection.readText()
		connection.waitUntilClosed()
	})
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{}))

	if got := receive(t, pongs, "the pong after the ignored frames"); got != `{"type":"pong","ts":3}` {
		t.Fatalf("got %s", got)
	}
}

func TestAMalformedTextFrameClosesTheConnectionAndTheOutpostRedials(t *testing.T) {
	for _, malformed := range []string{`{"type":`, `["an","array"]`} {
		t.Run(malformed, func(t *testing.T) {
			var connectionCount atomic.Int32
			redialed := make(chan struct{}, 1)
			server := startStubServer(t, func(connection *stubConnection) {
				if connectionCount.Add(1) == 1 {
					connection.sendText(malformed)
					connection.waitUntilClosed()
					return
				}
				redialed <- struct{}{}
				connection.waitUntilClosed()
			})
			runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
				Sleep: redialAtOnce,
			}))

			receive(t, redialed, "the redial after the malformed frame")
		})
	}
}

func TestADialCycleThatCrashesIsRedialed(t *testing.T) {
	connected := make(chan struct{}, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connected <- struct{}{}
		connection.waitUntilClosed()
	})
	var terminalsCalls atomic.Int32
	sleeps := newRecordedSleeps()
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Sleep:  sleeps.sleep,
		Jitter: upperBoundJitter,
		Terminals: func() wire.HelloTerminals {
			if terminalsCalls.Add(1) == 1 {
				panic("terminal table bug")
			}
			return nil
		},
	}))

	if got := sleeps.next(t); got != time.Second {
		t.Fatalf("slept %v after the crashed cycle, want 1s", got)
	}
	receive(t, connected, "the connection after the crashed cycle")
}

func TestAHandlerRepliesThroughTheSessionAndFramesKeepTheirOrder(t *testing.T) {
	type received struct {
		binary bool
		data   string
	}
	frames := make(chan received, 3)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.send(wire.Attach{TerminalID: 5})
		for range 3 {
			messageType, data, err := connection.read()
			if err != nil {
				t.Errorf("stub server read: %v", err)
				return
			}
			frames <- received{binary: messageType != 1, data: string(data)}
		}
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	client.Handle("attach", func(ctx context.Context, session *outpost.Session, _ wire.Message) error {
		if err := session.SendFrame(ctx, 5, []byte("replayed")); err != nil {
			return err
		}
		if err := session.Send(ctx, wire.AttachDone{TerminalID: 5}); err != nil {
			return err
		}
		return session.SendFrame(ctx, 5, []byte("live"))
	})
	runInBackground(t, client)

	want := []received{
		{binary: true, data: "\x00\x00\x00\x05replayed"},
		{binary: false, data: `{"type":"attach_done","terminal_id":5}`},
		{binary: true, data: "\x00\x00\x00\x05live"},
	}
	for index := range want {
		if got := receive(t, frames, "a frame from the handler"); got != want[index] {
			t.Errorf("frame %d: got %+v, want %+v", index, got, want[index])
		}
	}
}

func TestBinaryFramesReachTheFrameHandlerWithTheirTerminalID(t *testing.T) {
	type stdin struct {
		terminalID uint32
		payload    string
	}
	inputs := make(chan stdin, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.sendBinary(wire.EncodeFrame(42, []byte("ls\n")))
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	client.HandleFrames(func(_ context.Context, _ *outpost.Session, terminalID uint32, payload []byte) error {
		inputs <- stdin{terminalID: terminalID, payload: string(payload)}
		return nil
	})
	runInBackground(t, client)

	if got := receive(t, inputs, "the stdin frame"); got != (stdin{terminalID: 42, payload: "ls\n"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestASessionRefusesToSendAfterItsConnectionEnded(t *testing.T) {
	server := startStubServer(t, func(connection *stubConnection) {
		connection.send(wire.Kill{TerminalID: 1})
		connection.closeWith(1000, "")
	})
	sessions := make(chan *outpost.Session, 1)
	sleeps := newRecordedSleeps()
	client := newClient(t, []string{server.URL}, outpost.Options{Sleep: sleeps.sleep})
	client.Handle("kill", func(_ context.Context, session *outpost.Session, _ wire.Message) error {
		select {
		case sessions <- session:
		default:
		}
		return nil
	})
	runInBackground(t, client)

	session := receive(t, sessions, "the session")
	sleeps.next(t)
	err := session.Send(context.Background(), wire.Pong{TS: []byte("1")})
	if !errors.Is(err, outpost.ErrDisconnected) {
		t.Fatalf("got %v, want ErrDisconnected", err)
	}
}

func TestRunEndsWhenItsContextIsCancelledWhileConnected(t *testing.T) {
	connected := make(chan struct{}, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connected <- struct{}{}
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- client.Run(ctx) }()

	receive(t, connected, "the connection")
	cancel()
	if err := receive(t, finished, "Run to return"); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestNewRefusesAnEndpointThatIsNotHTTP(t *testing.T) {
	_, err := outpost.New(outpost.Config{Endpoints: []string{"ftp://server.example"}, Credential: testCredential}, outpost.Options{})
	if err == nil || !strings.Contains(err.Error(), "ftp://server.example") {
		t.Fatalf("got %v", err)
	}
}

func TestConnectHooksRunOncePerAcceptedHelloBeforeAnyHandler(t *testing.T) {
	server := startStubServer(t, func(connection *stubConnection) {
		connection.send(wire.Kill{TerminalID: 1})
		connection.closeWith(1000, "")
	})
	events := make(chan string, 8)
	sleeps := newRecordedSleeps()
	client := newClient(t, []string{server.URL}, outpost.Options{Sleep: sleeps.sleep})
	record := func(ctx context.Context, event string) {
		select {
		case events <- event:
		case <-ctx.Done():
		}
	}
	client.OnConnect(func(ctx context.Context, session *outpost.Session) {
		if err := session.Send(context.Background(), wire.Pong{TS: []byte("1")}); err != nil {
			t.Errorf("send from the connect hook: %v", err)
		}
		record(ctx, "first hook")
	})
	client.OnConnect(func(ctx context.Context, _ *outpost.Session) { record(ctx, "second hook") })
	client.Handle("kill", func(ctx context.Context, _ *outpost.Session, _ wire.Message) error {
		record(ctx, "kill")
		return nil
	})
	runInBackground(t, client)

	for _, want := range []string{"first hook", "second hook", "kill", "first hook", "second hook", "kill"} {
		if got := receive(t, events, want); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		if want == "kill" {
			sleeps.next(t)
		}
	}
}

func TestAConnectHookThatPanicsDoesNotEndTheConnection(t *testing.T) {
	pongs := make(chan string, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		connection.sendText(`{"type":"ping","ts":5}`)
		pongs <- connection.readText()
		connection.waitUntilClosed()
	})
	client := newClient(t, []string{server.URL}, outpost.Options{})
	client.OnConnect(func(context.Context, *outpost.Session) { panic("hook crashed") })
	runInBackground(t, client)

	if got, want := receive(t, pongs, "the pong"), `{"type":"pong","ts":5}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestHelloCarriesTheConfigStatesReadAtEachDial(t *testing.T) {
	hellos := make(chan wire.Hello, 1)
	server := startStubServer(t, func(connection *stubConnection) {
		hellos <- connection.Hello
		connection.waitUntilClosed()
	})
	applied := "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	failure := "the server refused the fetch: 404 Not Found"
	runInBackground(t, newClient(t, []string{server.URL}, outpost.Options{
		Config: func() wire.ConfigStates {
			return wire.ConfigStates{"claude": {Hash: &applied}, "pi": {Error: &failure}}
		},
	}))

	hello := receive(t, hellos, "the hello")

	if len(hello.Config) != 2 || hello.Config["claude"].Hash == nil || *hello.Config["claude"].Hash != applied ||
		hello.Config["pi"].Error == nil || *hello.Config["pi"].Error != failure || hello.Config["pi"].Hash != nil {
		t.Fatalf("hello.config = %+v; want the given states", hello.Config)
	}
}
