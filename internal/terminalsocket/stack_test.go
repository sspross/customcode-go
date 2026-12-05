package terminalsocket_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/terminalsocket"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	waitSeconds          = 5
	quietMilliseconds    = 300
	maxViewerFrameBytes  = 4 << 20
	viewerInboxFrames    = 4096
	websiteDirectory     = "~/website"
	switchingProtocols   = 101
	exitedWithZero       = `{"type":"exit","exitCode":0}`
	respawned            = `{"type":"respawned"}`
	unreachable          = `{"type":"unreachable"}`
	reachable            = `{"type":"reachable"}`
	defaultColumns       = 80
	defaultRows          = 24
	serverScrollbackSize = 1_000_000
)

type stack struct {
	fakeoutpost.Stack
	servedViewers *atomic.Int64
}

func newStack(t *testing.T) stack {
	t.Helper()
	return newStackOn(t, nil)
}

func newStackOn(t *testing.T, hub *outposthub.Hub) stack {
	t.Helper()
	return stackOver(t, apitest.NewServerWithHub(t, apitest.ServerURL, hub))
}

func stackOver(t *testing.T, server apitest.Server) stack {
	t.Helper()
	servedViewers := &atomic.Int64{}
	registered := server.Handler
	server.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, terminalPathPrefix) {
			servedViewers.Add(1)
			defer servedViewers.Add(-1)
		}
		registered.ServeHTTP(writer, request)
	})
	return stack{Stack: fakeoutpost.StackOver(t, server), servedViewers: servedViewers}
}

type workplace struct {
	machine    fakeoutpost.Machine
	projectID  int
	sessionID  int
	terminalID int
}

func (s stack) workplaceIn(machineName, remoteDirectory string) workplace {
	s.T.Helper()
	machine := s.Enroll(machineName)
	var project struct {
		ID int `json:"id"`
	}
	projectBody, err := json.Marshal(map[string]any{"name": "website", "machine_id": machine.ID, "remote_dir": remoteDirectory})
	if err != nil {
		s.T.Fatal(err)
	}
	s.Post(http.StatusCreated, "/api/projects", string(projectBody), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.Post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	return workplace{machine: machine, projectID: project.ID, sessionID: opened.SessionID, terminalID: s.newTerminal(opened.SessionID)}
}

func (s stack) workplace() workplace {
	s.T.Helper()
	return s.workplaceIn("laptop", websiteDirectory)
}

func (s stack) newTerminal(sessionID int) int {
	s.T.Helper()
	var terminal struct {
		ID int `json:"id"`
	}
	s.Post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", sessionID), "", &terminal)
	return terminal.ID
}

type handshake struct {
	socket *websocket.Conn
	status int
	err    error
}

func (s stack) dial(path, origin string, cookies []*http.Cookie) handshake {
	s.T.Helper()
	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	for _, cookie := range cookies {
		header.Add("Cookie", cookie.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	defer cancel()
	socket, response, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.Endpoint, "http")+path, &websocket.DialOptions{HTTPHeader: header})
	result := handshake{socket: socket, err: err}
	if response != nil {
		result.status = response.StatusCode
		if response.Body != nil {
			_ = response.Body.Close()
		}
	}
	if socket != nil {
		socket.SetReadLimit(maxViewerFrameBytes)
		s.T.Cleanup(func() { _ = socket.CloseNow() })
	}
	return result
}

const terminalPathPrefix = "/ws/terminal/"

func terminalPath(terminalID int) string {
	return fmt.Sprintf(terminalPathPrefix+"%d/", terminalID)
}

type viewerFrame struct {
	isControl bool
	data      []byte
}

type viewer struct {
	t      *testing.T
	socket *websocket.Conn
	frames chan viewerFrame
	closed chan struct{}

	servedViewers *atomic.Int64
}

func (s stack) silentViewer(terminalID int) *viewer {
	s.T.Helper()
	dialed := s.dial(terminalPath(terminalID), originOfTheServer, s.Cookies)
	if dialed.err != nil || dialed.status != switchingProtocols {
		s.T.Fatalf("viewer of terminal %d: status = %d, err = %v; want an accepted socket", terminalID, dialed.status, dialed.err)
	}
	return &viewer{
		t: s.T, socket: dialed.socket, frames: make(chan viewerFrame, viewerInboxFrames), closed: make(chan struct{}),
		servedViewers: s.servedViewers,
	}
}

func (s stack) view(terminalID int) *viewer {
	s.T.Helper()
	opened := s.silentViewer(terminalID)
	opened.startReading()
	return opened
}

func (v *viewer) startReading() {
	go func() {
		defer close(v.closed)
		for {
			messageType, data, err := v.socket.Read(context.Background())
			if err != nil {
				return
			}
			v.frames <- viewerFrame{isControl: messageType == websocket.MessageText, data: data}
		}
	}()
}

func (v *viewer) write(messageType websocket.MessageType, data []byte) {
	v.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	defer cancel()
	if err := v.socket.Write(ctx, messageType, data); err != nil {
		v.t.Fatalf("viewer write: %v", err)
	}
}

func (v *viewer) typeInto(keys string) {
	v.t.Helper()
	v.write(websocket.MessageBinary, []byte(keys))
}

func (v *viewer) say(control string) {
	v.t.Helper()
	v.write(websocket.MessageText, []byte(control))
}

func (v *viewer) next() viewerFrame {
	v.t.Helper()
	select {
	case frame := <-v.frames:
		return frame
	case <-time.After(waitSeconds * time.Second):
		v.t.Fatal("timed out waiting for a frame from the server")
	}
	return viewerFrame{}
}

func (v *viewer) expectOutput(want string) {
	v.t.Helper()
	var got []byte
	for len(got) < len(want) {
		frame := v.next()
		if frame.isControl {
			v.t.Fatalf("control frame %s after the output %q; want the output %q", frame.data, got, want)
		}
		got = append(got, frame.data...)
	}
	if string(got) != want {
		v.t.Fatalf("output = %q; want %q", got, want)
	}
}

func (v *viewer) expectControl(want string) {
	v.t.Helper()
	frame := v.next()
	if !frame.isControl || string(frame.data) != want {
		v.t.Fatalf("frame = %q (control: %v); want the control frame %s", frame.data, frame.isControl, want)
	}
}

func (v *viewer) outputUntil(marker string) string {
	v.t.Helper()
	var got []byte
	for !bytes.Contains(got, []byte(marker)) {
		var frame viewerFrame
		select {
		case frame = <-v.frames:
		case <-time.After(waitSeconds * time.Second):
			v.t.Fatalf("timed out after the output %q; want output holding %q", got, marker)
		}
		if frame.isControl {
			v.t.Fatalf("control frame %s after the output %q; want output holding %q", frame.data, got, marker)
		}
		got = append(got, frame.data...)
	}
	return string(got)
}

func (v *viewer) expectQuiet() {
	v.t.Helper()
	select {
	case frame := <-v.frames:
		v.t.Fatalf("frame = %q (control: %v); want nothing sent", frame.data, frame.isControl)
	case <-time.After(quietMilliseconds * time.Millisecond):
	}
}

func (v *viewer) close() {
	v.t.Helper()
	servedBefore := v.servedViewers.Load()
	_ = v.socket.Close(websocket.StatusNormalClosure, "")
	select {
	case <-v.closed:
	case <-time.After(waitSeconds * time.Second):
		v.t.Fatal("the viewer's socket never finished closing")
	}
	waittest.Until(v.t, "the server finished serving the closed viewer", func() bool { return v.servedViewers.Load() < servedBefore })
}

func expectSpawn(t *testing.T, outpost *fakeoutpost.Outpost, want wire.Spawn) {
	t.Helper()
	got, isSpawn := outpost.Next().(wire.Spawn)
	if !isSpawn || fmt.Sprintf("%#v", got) != fmt.Sprintf("%#v", want) {
		t.Fatalf("the Outpost got %#v; want %#v", got, want)
	}
}

func spawnOf(terminalID, columns, rows int) wire.Spawn {
	return wire.Spawn{
		TerminalID:      uint32(terminalID),
		Dir:             websiteDirectory,
		Env:             map[string]string{"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1", "TERM": "xterm-256color"},
		Cols:            columns,
		Rows:            rows,
		ScrollbackBytes: serverScrollbackSize,
	}
}

func (s stack) started(place workplace) (*fakeoutpost.Outpost, *viewer) {
	s.T.Helper()
	outpost := s.Connect(place.machine)
	first := s.view(place.terminalID)
	expectSpawn(s.T, outpost, spawnOf(place.terminalID, defaultColumns, defaultRows))
	outpost.Send(wire.SpawnResult{TerminalID: uint32(place.terminalID), OK: true})
	return outpost, first
}

func expectMessage(t *testing.T, outpost *fakeoutpost.Outpost, want wire.Message) {
	t.Helper()
	if got := outpost.Next(); got != want {
		t.Fatalf("the Outpost got %#v; want %#v", got, want)
	}
}

func (v *viewer) expectExitAfterOutput(want string) {
	v.t.Helper()
	for {
		frame := v.next()
		if !frame.isControl {
			continue
		}
		if string(frame.data) != want {
			v.t.Fatalf("control frame = %s; want %s", frame.data, want)
		}
		return
	}
}
