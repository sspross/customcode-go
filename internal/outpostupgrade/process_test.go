package outpostupgrade_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostupgrade"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	oldVersion        = "1.0.0"
	newVersion        = "1.1.0"
	processWaitSecond = 60
)

func buildOutpost(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "outpost")
	command := exec.Command("go", "build", "-ldflags", "-X github.com/sspross/customcode-go/internal/version.Version="+version, "-o", path, "../../cmd/outpost")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build the Outpost %s: %v\n%s", version, err, output)
	}
	return path
}

type releaseServer struct {
	url      string
	hellos   chan wire.Hello
	failures chan wire.UpgradeFailed
}

func startReleaseServer(t *testing.T, newBuildPath string, answersNewBuild bool) *releaseServer {
	t.Helper()
	newBuild, err := os.ReadFile(newBuildPath)
	if err != nil {
		t.Fatal(err)
	}
	newBuildSHA256, err := outpost.FileSHA256(newBuildPath)
	if err != nil {
		t.Fatal(err)
	}
	release := &releaseServer{hellos: make(chan wire.Hello, 64), failures: make(chan wire.UpgradeFailed, 64)}
	ctx, cancel := context.WithCancel(context.Background())
	var handlers handlerCount
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+buildPath, func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write(newBuild)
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
		_, frame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		message, _ := wire.Decode(frame)
		hello, isHello := message.(wire.Hello)
		if !isHello {
			return
		}
		release.hellos <- hello
		if hello.Version == newVersion && !answersNewBuild {
			return
		}
		helloOK, _ := wire.Encode(wire.HelloOK{MachineID: 7, Name: "laptop", ServerVersion: newVersion})
		_ = conn.Write(ctx, websocket.MessageText, helloOK)
		if hello.Version == oldVersion {
			upgrade, _ := wire.Encode(wire.Upgrade{URL: buildPath, SHA256: newBuildSHA256, Version: newVersion})
			_ = conn.Write(ctx, websocket.MessageText, upgrade)
		}
		for {
			_, frame, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if failure, isFailure := decoded(frame).(wire.UpgradeFailed); isFailure {
				release.failures <- failure
			}
		}
	})
	httpServer := httptest.NewServer(mux)
	t.Cleanup(func() {
		cancel()
		httpServer.CloseClientConnections()
		handlers.waitForAll()
		httpServer.Close()
	})
	release.url = httpServer.URL
	return release
}

func decoded(frame []byte) wire.Message {
	message, err := wire.Decode(frame)
	if err != nil {
		return wire.Unknown{}
	}
	return message
}

type installedOutpost struct {
	binaryPath string
	process    *exec.Cmd
	stderr     *bytes.Buffer
}

func runInstalledOutpost(t *testing.T, builtPath, serverURL string, windowSeconds string) *installedOutpost {
	t.Helper()
	homeDirectory := t.TempDir()
	binaryPath := outpostpath.Binary(homeDirectory)
	if err := os.MkdirAll(filepath.Dir(binaryPath), 0o700); err != nil {
		t.Fatal(err)
	}
	built, err := os.ReadFile(builtPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binaryPath, built, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(filepath.Dir(binaryPath), "config.json")
	if err := outpost.WriteConfig(configPath, outpost.Config{Endpoints: []string{serverURL}, Credential: "secret-credential"}); err != nil {
		t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	process := exec.Command(binaryPath, "run")
	process.Dir = homeDirectory
	process.Stderr = stderr
	process.Env = []string{
		"HOME=" + homeDirectory,
		"PATH=" + os.Getenv("PATH"),
		"SHELL=/bin/sh",
		"CUSTOMCODE_OUTPOST_CONFIG=" + configPath,
		"CUSTOMCODE_OUTPOST_UPGRADE_WINDOW_SECONDS=" + windowSeconds,
	}
	everyDescendantExited, heldByEveryDescendant, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = everyDescendantExited.Close() })
	process.ExtraFiles = []*os.File{heldByEveryDescendant}
	err = process.Start()
	_ = heldByEveryDescendant.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Process.Signal(syscall.SIGTERM)
		_ = process.Wait()
		_ = everyDescendantExited.SetReadDeadline(time.Now().Add(processWaitSecond * time.Second))
		if _, err := everyDescendantExited.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Errorf("processes the Outpost started still run in its home directory: %v", err)
		}
		if t.Failed() {
			t.Logf("Outpost log:\n%s", stderr.String())
		}
	})
	return &installedOutpost{binaryPath: binaryPath, process: process, stderr: stderr}
}

func (installed *installedOutpost) assertSameProcessStillRuns(t *testing.T) {
	t.Helper()
	if err := installed.process.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the process that was started no longer runs: %v", err)
	}
}

func within[T any](t *testing.T, channel <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(processWaitSecond * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func assertFileHasHashOf(t *testing.T, path, builtPath string) {
	t.Helper()
	got, gotErr := outpost.FileSHA256(path)
	want, wantErr := outpost.FileSHA256(builtPath)
	if gotErr != nil || wantErr != nil || got != want {
		t.Errorf("%s has SHA-256 %s (%v), want %s (%v)", path, got, gotErr, want, wantErr)
	}
}

func TestAnOutpostWithoutASupervisorUpgradesInPlaceAndSaysHelloAsTheNewVersion(t *testing.T) {
	oldBuild, newBuild := buildOutpost(t, oldVersion), buildOutpost(t, newVersion)
	release := startReleaseServer(t, newBuild, true)

	installed := runInstalledOutpost(t, oldBuild, release.url, "30")

	if first := within(t, release.hellos, "the first hello"); first.Version != oldVersion {
		t.Fatalf("first hello carries version %q", first.Version)
	}
	second := within(t, release.hellos, "the hello of the new build")
	newBuildSHA256, _ := outpost.FileSHA256(newBuild)
	if second.Version != newVersion || second.SHA256 != newBuildSHA256 {
		t.Fatalf("second hello = version %q hash %q, want the new build", second.Version, second.SHA256)
	}
	installed.assertSameProcessStillRuns(t)
	assertFileHasHashOf(t, installed.binaryPath, newBuild)
	assertFileHasHashOf(t, installed.binaryPath+outpostupgrade.PreviousSuffix, oldBuild)
	deadline := time.Now().Add(processWaitSecond * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(filepath.Dir(installed.binaryPath), outpostupgrade.StateFileName)); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the upgrade was never confirmed")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestANewBuildTheServerNeverAnswersGivesWayToThePreviousBuildWhichReportsTheTarget(t *testing.T) {
	oldBuild, newBuild := buildOutpost(t, oldVersion), buildOutpost(t, newVersion)
	release := startReleaseServer(t, newBuild, false)

	installed := runInstalledOutpost(t, oldBuild, release.url, "2")

	if first := within(t, release.hellos, "the first hello"); first.Version != oldVersion {
		t.Fatalf("first hello carries version %q", first.Version)
	}
	if second := within(t, release.hellos, "the hello of the new build"); second.Version != newVersion {
		t.Fatalf("second hello carries version %q, want the new build trying", second.Version)
	}
	for {
		if hello := within(t, release.hellos, "the previous build to say hello again"); hello.Version == oldVersion {
			break
		}
	}
	newBuildSHA256, _ := outpost.FileSHA256(newBuild)
	for range 2 {
		failure := within(t, release.failures, "the failed target to be reported")
		if failure.Version != newVersion || failure.SHA256 != newBuildSHA256 {
			t.Fatalf("failure = %#v, want the new build named", failure)
		}
	}
	installed.assertSameProcessStillRuns(t)
	assertFileHasHashOf(t, installed.binaryPath, oldBuild)
	select {
	case hello := <-release.hellos:
		t.Errorf("another hello arrived (version %q): the failed target was tried again", hello.Version)
	case <-time.After(3 * time.Second):
	}
}
