package outpostupgrade_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostupgrade"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	testWaitSeconds   = 10
	runningBuild      = "the running build\n"
	passingBuild      = "#!/bin/sh\nexit 0\n"
	failingBuild      = "#!/bin/sh\necho 'no PTY on this Machine' >&2\nexit 1\n"
	buildPath         = "/outpost/bin/linux-arm64"
	longWindowSeconds = 3600
)

func hashOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

type server struct {
	t           *testing.T
	url         string
	served      atomic.Value
	downloads   atomic.Int32
	connections chan *websocket.Conn
	answersLock sync.Mutex
	answers     bool
}

type handlerCount struct {
	lock    sync.Mutex
	stopped bool
	running sync.WaitGroup
}

func (count *handlerCount) enter() (admitted bool) {
	count.lock.Lock()
	defer count.lock.Unlock()
	if count.stopped {
		return false
	}
	count.running.Add(1)
	return true
}

func (count *handlerCount) leave() { count.running.Done() }

func (count *handlerCount) waitForAll() {
	count.lock.Lock()
	count.stopped = true
	count.lock.Unlock()
	count.running.Wait()
}

func startServer(t *testing.T) *server {
	t.Helper()
	stub := &server{t: t, connections: make(chan *websocket.Conn, 8), answers: true}
	stub.served.Store("")
	ctx, cancel := context.WithCancel(context.Background())
	var handlers handlerCount
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+buildPath, func(writer http.ResponseWriter, _ *http.Request) {
		stub.downloads.Add(1)
		_, _ = writer.Write([]byte(stub.served.Load().(string)))
	})
	mux.HandleFunc(wire.OutpostPath, func(writer http.ResponseWriter, request *http.Request) {
		if !handlers.enter() {
			return
		}
		defer handlers.leave()
		conn, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
		stub.answersLock.Lock()
		answers := stub.answers
		stub.answersLock.Unlock()
		if !answers {
			return
		}
		helloOK, _ := wire.Encode(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: "1.5.0"})
		if err := conn.Write(ctx, websocket.MessageText, helloOK); err != nil {
			return
		}
		select {
		case stub.connections <- conn:
			<-ctx.Done()
		case <-ctx.Done():
		}
	})
	httpServer := httptest.NewServer(mux)
	t.Cleanup(func() {
		cancel()
		httpServer.CloseClientConnections()
		handlers.waitForAll()
		httpServer.Close()
	})
	stub.url = httpServer.URL
	return stub
}

func (stub *server) refuseEveryHello() {
	stub.answersLock.Lock()
	defer stub.answersLock.Unlock()
	stub.answers = false
}

func (stub *server) nextConnection() *websocket.Conn {
	stub.t.Helper()
	select {
	case conn := <-stub.connections:
		return conn
	case <-time.After(testWaitSeconds * time.Second):
		stub.t.Fatal("timed out waiting for the Outpost to connect")
		return nil
	}
}

func send(t *testing.T, conn *websocket.Conn, message wire.Message) {
	t.Helper()
	encoded, err := wire.Encode(message)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(context.Background(), websocket.MessageText, encoded); err != nil {
		t.Fatal(err)
	}
}

func nextMessage(t *testing.T, conn *websocket.Conn) wire.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testWaitSeconds*time.Second)
	defer cancel()
	_, frame, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read from the Outpost: %v", err)
	}
	message, err := wire.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func nextFailure(t *testing.T, conn *websocket.Conn) wire.UpgradeFailed {
	t.Helper()
	message := nextMessage(t, conn)
	failure, isFailure := message.(wire.UpgradeFailed)
	if !isFailure {
		t.Fatalf("the Outpost sent %#v, want upgrade_failed", message)
	}
	return failure
}

func assertStillServing(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	send(t, conn, wire.Ping{})
	if message := nextMessage(t, conn); message.Type() != (wire.Pong{}).Type() {
		t.Fatalf("the Outpost answered a ping with %#v", message)
	}
}

type execCall struct {
	binaryPath string
	arguments  []string
}

type machine struct {
	t          *testing.T
	binaryPath string
	execs      chan execCall
	execError  error
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	binaryPath := filepath.Join(t.TempDir(), "outpost")
	if err := os.WriteFile(binaryPath, []byte(runningBuild), 0o700); err != nil {
		t.Fatal(err)
	}
	return &machine{t: t, binaryPath: binaryPath, execs: make(chan execCall, 4)}
}

func (host *machine) startOutpost(serverURL, runningContent string, options outpostupgrade.Options) {
	host.t.Helper()
	client, err := outpost.New(outpost.Config{Endpoints: []string{serverURL}, Credential: "secret-credential"}, outpost.Options{
		Hostname: "laptop",
		Sleep: func(ctx context.Context, _ time.Duration) error {
			select {
			case <-time.After(10 * time.Millisecond):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
	if err != nil {
		host.t.Fatal(err)
	}
	options.BinaryPath = host.binaryPath
	options.RunningSHA256 = hashOf(runningContent)
	options.Arguments = []string{"run"}
	options.Exec = func(binaryPath string, arguments, _ []string) error {
		host.execs <- execCall{binaryPath: binaryPath, arguments: arguments}
		return host.execError
	}
	if options.ConnectWindow == 0 {
		options.ConnectWindow = longWindowSeconds * time.Second
	}
	outpostupgrade.New(options).Register(client)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = client.Run(ctx)
	}()
	host.t.Cleanup(func() {
		cancel()
		<-finished
	})
}

func (host *machine) nextExec() execCall {
	host.t.Helper()
	select {
	case call := <-host.execs:
		return call
	case <-time.After(testWaitSeconds * time.Second):
		host.t.Fatal("timed out waiting for the process to be replaced")
		return execCall{}
	}
}

func (host *machine) assertNothingSwapped() {
	host.t.Helper()
	if content := host.read("outpost"); content != runningBuild {
		host.t.Errorf("the binary holds %q, want the running build", content)
	}
	entries, err := os.ReadDir(filepath.Dir(host.binaryPath))
	if err != nil {
		host.t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "outpost" && entry.Name() != outpostupgrade.StateFileName {
			host.t.Errorf("left behind beside the binary: %s", entry.Name())
		}
	}
	select {
	case call := <-host.execs:
		host.t.Errorf("the process was replaced: %#v", call)
	default:
	}
}

func (host *machine) read(name string) string {
	host.t.Helper()
	content, err := os.ReadFile(filepath.Join(filepath.Dir(host.binaryPath), name))
	if err != nil {
		host.t.Fatal(err)
	}
	return string(content)
}

func (host *machine) exists(name string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(host.binaryPath), name))
	return err == nil
}

func (host *machine) waitUntilGone(name string) {
	host.t.Helper()
	deadline := time.Now().Add(testWaitSeconds * time.Second)
	for host.exists(name) {
		if time.Now().After(deadline) {
			host.t.Fatalf("%s is still there", name)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func upgradeTo(content string) wire.Upgrade {
	return wire.Upgrade{URL: buildPath, SHA256: hashOf(content), Version: "1.5.0"}
}

func TestADownloadWithAnotherHashIsNotSwappedInAndIsReported(t *testing.T) {
	stub := startServer(t)
	stub.served.Store("tampered with on the way\n")
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, upgradeTo(passingBuild))

	failure := nextFailure(t, conn)
	if failure.Version != "1.5.0" || failure.SHA256 != hashOf(passingBuild) {
		t.Errorf("failure names %q %q, want the offered target", failure.Version, failure.SHA256)
	}
	if !strings.Contains(failure.Error, "SHA-256") {
		t.Errorf("error %q does not name the hash", failure.Error)
	}
	assertStillServing(t, conn)
	host.assertNothingSwapped()
}

func TestAHashMismatchIsTriedAgainWhenTheServerOffersTheTargetAgain(t *testing.T) {
	stub := startServer(t)
	stub.served.Store("tampered with on the way\n")
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()
	send(t, conn, upgradeTo(passingBuild))
	nextFailure(t, conn)

	stub.served.Store(passingBuild)
	send(t, conn, upgradeTo(passingBuild))

	host.nextExec()
	if content := host.read("outpost"); content != passingBuild {
		t.Errorf("the binary holds %q, want the new build", content)
	}
}

func TestABuildFailingItsSelfTestIsNotSwappedInAndIsReported(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(failingBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, upgradeTo(failingBuild))

	failure := nextFailure(t, conn)
	if failure.SHA256 != hashOf(failingBuild) || !strings.Contains(failure.Error, "self-test") || !strings.Contains(failure.Error, "no PTY on this Machine") {
		t.Errorf("failure = %#v, want the self-test and its last line named", failure)
	}
	assertStillServing(t, conn)
	host.assertNothingSwapped()
}

func TestABuildThatFailedItsSelfTestIsNotDownloadedAgainUntilAnotherHashIsOffered(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(failingBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()
	send(t, conn, upgradeTo(failingBuild))
	first := nextFailure(t, conn)

	send(t, conn, upgradeTo(failingBuild))

	if again := nextFailure(t, conn); again != first {
		t.Errorf("second answer = %#v, want %#v", again, first)
	}
	if downloads := stub.downloads.Load(); downloads != 1 {
		t.Errorf("%d downloads, want 1", downloads)
	}

	stub.served.Store(passingBuild)
	send(t, conn, upgradeTo(passingBuild))

	host.nextExec()
	if content := host.read("outpost"); content != passingBuild {
		t.Errorf("the binary holds %q, want the build with the other hash", content)
	}
}

func TestABuildThatFailedIsTriedAgainWhenTheUserAsksForItWithTheButton(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(failingBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()
	send(t, conn, upgradeTo(failingBuild))
	first := nextFailure(t, conn)

	askedFor := upgradeTo(failingBuild)
	askedFor.Retry = true
	send(t, conn, askedFor)

	if again := nextFailure(t, conn); again != first {
		t.Errorf("answer to the retry = %#v, want the self-test to fail again as %#v", again, first)
	}
	if downloads := stub.downloads.Load(); downloads != 2 {
		t.Errorf("%d downloads, want 2: the retry downloads the build again", downloads)
	}
	host.assertNothingSwapped()
}

func TestARecordedFailedTargetIsReportedAfterEveryHelloOK(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(failingBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()
	send(t, conn, upgradeTo(failingBuild))
	first := nextFailure(t, conn)

	_ = conn.Close(websocket.StatusGoingAway, "restart")

	if again := nextFailure(t, stub.nextConnection()); again != first {
		t.Errorf("after the reconnect = %#v, want %#v", again, first)
	}
}

func TestAGoodBuildReplacesTheBinaryAtItsPathKeepsThePreviousOneAndReplacesTheProcess(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(passingBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, upgradeTo(passingBuild))

	call := host.nextExec()
	if call.binaryPath != host.binaryPath || len(call.arguments) != 2 || call.arguments[0] != host.binaryPath || call.arguments[1] != "run" {
		t.Errorf("replaced with %#v, want the binary path and its run argument", call)
	}
	if content := host.read("outpost"); content != passingBuild {
		t.Errorf("the binary holds %q, want the new build", content)
	}
	if content := host.read("outpost" + outpostupgrade.PreviousSuffix); content != runningBuild {
		t.Errorf("the previous binary holds %q, want the build that ran before", content)
	}
	information, err := os.Stat(host.binaryPath)
	if err != nil || information.Mode().Perm()&0o100 == 0 {
		t.Errorf("the new binary is not executable: %v %v", information.Mode(), err)
	}
}

func TestABuildThatCannotBeStartedIsPutBackAndReported(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(passingBuild)
	host := newMachine(t)
	host.execError = errors.New("exec format error")
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, upgradeTo(passingBuild))

	failure := nextFailure(t, conn)
	if !strings.Contains(failure.Error, "exec format error") {
		t.Errorf("error %q does not name the cause", failure.Error)
	}
	if content := host.read("outpost"); content != runningBuild {
		t.Errorf("the binary holds %q, want the running build back", content)
	}
	assertStillServing(t, conn)
}

func (host *machine) recordSwapTo(content string, swappedAt time.Time) {
	host.t.Helper()
	directory := filepath.Dir(host.binaryPath)
	if err := os.WriteFile(host.binaryPath+outpostupgrade.PreviousSuffix, []byte(runningBuild), 0o700); err != nil {
		host.t.Fatal(err)
	}
	if err := os.WriteFile(host.binaryPath, []byte(content), 0o700); err != nil {
		host.t.Fatal(err)
	}
	record, _ := json.Marshal(map[string]any{"state": "pending", "version": "1.5.0", "sha256": hashOf(content), "swapped_at_unix_seconds": swappedAt.Unix()})
	if err := os.WriteFile(filepath.Join(directory, outpostupgrade.StateFileName), record, 0o600); err != nil {
		host.t.Fatal(err)
	}
}

func TestANewBuildThatReachesTheServerStaysAndKeepsThePreviousBinary(t *testing.T) {
	stub := startServer(t)
	host := newMachine(t)
	host.recordSwapTo(passingBuild, time.Now())

	host.startOutpost(stub.url, passingBuild, outpostupgrade.Options{ConnectWindow: 1500 * time.Millisecond})

	conn := stub.nextConnection()
	host.waitUntilGone(outpostupgrade.StateFileName)
	time.Sleep(1600 * time.Millisecond)
	assertStillServing(t, conn)
	if content := host.read("outpost"); content != passingBuild {
		t.Errorf("the binary holds %q, want the new build", content)
	}
	if content := host.read("outpost" + outpostupgrade.PreviousSuffix); content != runningBuild {
		t.Errorf("the previous binary holds %q", content)
	}
	select {
	case call := <-host.execs:
		t.Errorf("the process was replaced: %#v", call)
	default:
	}
}

func TestANewBuildThatCannotReachTheServerPutsThePreviousBinaryBackAndStartsIt(t *testing.T) {
	stub := startServer(t)
	stub.refuseEveryHello()
	host := newMachine(t)
	host.recordSwapTo(passingBuild, time.Now())

	host.startOutpost(stub.url, passingBuild, outpostupgrade.Options{ConnectWindow: 200 * time.Millisecond})

	call := host.nextExec()
	if call.binaryPath != host.binaryPath || call.arguments[1] != "run" {
		t.Errorf("replaced with %#v, want the unchanged binary path", call)
	}
	if content := host.read("outpost"); content != runningBuild {
		t.Errorf("the binary holds %q, want the previous build", content)
	}
}

func TestANewBuildRestartedAfterItsWindowFallsBackAtOnce(t *testing.T) {
	stub := startServer(t)
	stub.refuseEveryHello()
	host := newMachine(t)
	host.recordSwapTo(passingBuild, time.Now().Add(-2*longWindowSeconds*time.Second))

	host.startOutpost(stub.url, passingBuild, outpostupgrade.Options{})

	host.nextExec()
	if content := host.read("outpost"); content != runningBuild {
		t.Errorf("the binary holds %q, want the previous build", content)
	}
}

func TestThePreviousBuildReportsTheTargetItFellBackFromAndDoesNotRetryIt(t *testing.T) {
	stub := startServer(t)
	stub.refuseEveryHello()
	host := newMachine(t)
	host.recordSwapTo(passingBuild, time.Now())
	host.startOutpost(stub.url, passingBuild, outpostupgrade.Options{ConnectWindow: 200 * time.Millisecond})
	host.nextExec()

	answering := startServer(t)
	answering.served.Store(passingBuild)
	host.startOutpost(answering.url, runningBuild, outpostupgrade.Options{})

	conn := answering.nextConnection()
	failure := nextFailure(t, conn)
	if failure.Version != "1.5.0" || failure.SHA256 != hashOf(passingBuild) || !strings.Contains(failure.Error, "did not reach the server") {
		t.Errorf("failure = %#v, want the target that could not connect", failure)
	}

	send(t, conn, upgradeTo(passingBuild))

	if again := nextFailure(t, conn); again != failure {
		t.Errorf("answer to the same target = %#v, want %#v", again, failure)
	}
	if downloads := answering.downloads.Load(); downloads != 0 {
		t.Errorf("%d downloads of a target that failed, want 0", downloads)
	}
	host.assertNothingSwapped()
}

func TestAnUpgradeToTheRunningBuildDoesNothing(t *testing.T) {
	stub := startServer(t)
	stub.served.Store(runningBuild)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, upgradeTo(runningBuild))

	assertStillServing(t, conn)
	if downloads := stub.downloads.Load(); downloads != 0 {
		t.Errorf("%d downloads, want 0", downloads)
	}
	host.assertNothingSwapped()
}

func TestADownloadPathOutsideTheServerIsRefused(t *testing.T) {
	stub := startServer(t)
	host := newMachine(t)
	host.startOutpost(stub.url, runningBuild, outpostupgrade.Options{})
	conn := stub.nextConnection()

	send(t, conn, wire.Upgrade{URL: "https://elsewhere.example/outpost", SHA256: hashOf(passingBuild), Version: "1.5.0"})

	if failure := nextFailure(t, conn); !strings.Contains(failure.Error, "not a path on this Outpost's server") {
		t.Errorf("error %q", failure.Error)
	}
	host.assertNothingSwapped()
}
