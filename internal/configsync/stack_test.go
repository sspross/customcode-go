package configsync_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	_ "github.com/sspross/customcode-go/internal/configsync"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
	"github.com/sspross/customcode-go/internal/workspace"
)

const (
	release        = "1.4.0-rc.1"
	olderRelease   = "1.3.9"
	waitSeconds    = 5
	pollEvery      = 5 * time.Millisecond
	markerTerminal = 4242
	hashMemberName = "hash"
)

type stack struct {
	t         *testing.T
	server    apitest.Server
	cookies   []*http.Cookie
	hub       *outposthub.Hub
	endpoint  string
	connected chan int
}

func newStack(t *testing.T) *stack {
	t.Helper()
	before := version.Version
	version.Version = release
	t.Cleanup(func() { version.Version = before })
	hub := outposthub.New()
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	connected := make(chan int, 16)
	hub.OnConnect(func(_ context.Context, connection *outposthub.Connection, _ wire.Hello) {
		connected <- connection.MachineID()
	})
	return &stack{t: t, server: server, cookies: server.LogIn(t), hub: hub, endpoint: fakeoutpost.Listen(t, server), connected: connected}
}

func (s *stack) enroll(name string) fakeoutpost.Machine {
	s.t.Helper()
	return fakeoutpost.Enroll(s.t, s.server, s.cookies, name)
}

func (s *stack) connectReporting(machine fakeoutpost.Machine, outpostVersion string, states wire.ConfigStates) *fakeoutpost.Outpost {
	s.t.Helper()
	outpost := fakeoutpost.Dial(s.t, s.endpoint)
	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: machine.Name, Version: outpostVersion, OS: "linux", Arch: "amd64", Config: states})
	if first, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		s.t.Fatalf("first frame after hello = %#v; want hello_ok", first)
	}
	select {
	case <-s.connected:
	case <-time.After(waitSeconds * time.Second):
		s.t.Fatal("timed out waiting for the connect hooks")
	}
	return outpost
}

func (s *stack) connect(machine fakeoutpost.Machine, states wire.ConfigStates) *fakeoutpost.Outpost {
	s.t.Helper()
	return s.connectReporting(machine, release, states)
}

func (s *stack) write(section, path, text string) {
	s.t.Helper()
	ctx := context.Background()
	_, exists, err := s.server.Config.File(ctx, path, section)
	if err != nil {
		s.t.Fatalf("read %s of %s: %v", path, section, err)
	}
	if exists {
		err = s.server.Config.Save(ctx, path, text, section)
	} else {
		err = s.server.Config.Create(ctx, path, text, section)
	}
	if err != nil {
		s.t.Fatalf("write %s of %s: %v", path, section, err)
	}
}

func (s *stack) nextSyncs(outpost *fakeoutpost.Outpost, count int) []wire.Sync {
	s.t.Helper()
	syncs := make([]wire.Sync, 0, count)
	for range count {
		message := outpost.Next()
		sync, isSync := message.(wire.Sync)
		if !isSync {
			s.t.Fatalf("got %#v after %d of %d expected sync messages", message, len(syncs), count)
		}
		syncs = append(syncs, sync)
	}
	return syncs
}

func (s *stack) syncsForEveryHarness(outpost *fakeoutpost.Outpost) map[string]wire.Sync {
	s.t.Helper()
	byHarness := map[string]wire.Sync{}
	for position, sync := range s.nextSyncs(outpost, len(harness.All())) {
		if want := harness.All()[position].Key; sync.Harness != want {
			s.t.Fatalf("sync %d names %q; want %q", position, sync.Harness, want)
		}
		byHarness[sync.Harness] = sync
	}
	return byHarness
}

func (s *stack) assertNothingWasSentTo(machine fakeoutpost.Machine, outpost *fakeoutpost.Outpost) {
	s.t.Helper()
	connection, isConnected := s.hub.Connection(machine.ID)
	if !isConnected {
		s.t.Fatalf("machine %d is not connected", machine.ID)
	}
	if err := connection.Send(wire.Kill{TerminalID: markerTerminal}); err != nil {
		s.t.Fatalf("send the marker: %v", err)
	}
	if next, isMarker := outpost.Next().(wire.Kill); !isMarker || next.TerminalID != markerTerminal {
		s.t.Fatalf("the Outpost got %#v where nothing was expected", next)
	}
}

func (s *stack) fetch(path, credential string) apitest.Answer {
	s.t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	if credential != "" {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	recorder := httptest.NewRecorder()
	s.server.Handler.ServeHTTP(recorder, request)
	return apitest.Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.String()}
}

func (s *stack) fetchedMembers(sync wire.Sync, machine fakeoutpost.Machine) map[string]string {
	s.t.Helper()
	answer := s.fetch(sync.URL, machine.Credential)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("GET %s answered %d %s; want the tar", sync.URL, answer.Status, answer.Body)
	}
	unzipped, err := gzip.NewReader(bytes.NewReader([]byte(answer.Body)))
	if err != nil {
		s.t.Fatalf("GET %s is not gzip: %v", sync.URL, err)
	}
	members := map[string]string{}
	archive := tar.NewReader(unzipped)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return members
		}
		if err != nil {
			s.t.Fatalf("read the tar of %s: %v", sync.URL, err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		content, err := io.ReadAll(archive)
		if err != nil {
			s.t.Fatalf("read %s of the tar: %v", header.Name, err)
		}
		members[header.Name] = string(content)
	}
}

func (s *stack) appliedStates(syncs map[string]wire.Sync, machine fakeoutpost.Machine) wire.ConfigStates {
	s.t.Helper()
	states := wire.ConfigStates{}
	for key, sync := range syncs {
		states[key] = wire.ConfigState{Hash: new(s.fetchedMembers(sync, machine)[hashMemberName])}
	}
	return states
}

func (s *stack) waitUntil(what string, holds func() bool) {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for !holds() {
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(pollEvery)
	}
}

func (s *stack) reportApplied(machine fakeoutpost.Machine, outpost *fakeoutpost.Outpost, states wire.ConfigStates) {
	s.t.Helper()
	outpost.Send(wire.Tools{Config: states})
	connection, _ := s.hub.Connection(machine.ID)
	s.waitUntil("the tools report is kept", func() bool {
		return len(workspace.ConfigStates(s.hub, connection).Applied()) == len(states)
	})
}
