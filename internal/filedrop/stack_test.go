package filedrop_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/filedrop"
	"github.com/sspross/customcode-go/internal/httpserver"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	waitSeconds      = 5
	pollMilliseconds = 5
	uploadedName     = "Screen Shot.PNG"
	uploadedContent  = "IMGBYTES"
	spoolFolder      = "drops"
)

type stack struct {
	t             *testing.T
	server        apitest.Server
	cookies       []*http.Cookie
	endpoint      string
	terminals     *terminal.Registry
	dataDirectory string
}

func newStack(t *testing.T) stack {
	t.Helper()
	return newStackDroppingInto(t, "")
}

func newStackDroppingInto(t *testing.T, dropDirectory string) stack {
	t.Helper()
	terminals := terminal.NewRegistry()
	var dataDirectory string
	server := apitest.NewServerWith(t, func(dependencies *httpserver.Dependencies) {
		dependencies.Terminals = terminals
		dependencies.DropDirectory = dropDirectory
		dataDirectory = dependencies.DataDirectory
	})
	return stack{
		t: t, server: server, cookies: server.LogIn(t), endpoint: fakeoutpost.Listen(t, server),
		terminals: terminals, dataDirectory: dataDirectory,
	}
}

func (s stack) post(wantStatus int, path, body string, into any) {
	s.t.Helper()
	answer := s.server.Send(http.MethodPost, path, body, s.cookies...)
	if answer.Status != wantStatus {
		s.t.Fatalf("POST %s %s: status = %d, body = %s; want %d", path, body, answer.Status, answer.Body, wantStatus)
	}
	if err := json.Unmarshal([]byte(answer.Body), into); err != nil {
		s.t.Fatalf("POST %s answered %s: %v", path, answer.Body, err)
	}
}

func (s stack) terminalOfProject(projectBody map[string]any) (terminalID int) {
	s.t.Helper()
	encoded, err := json.Marshal(projectBody)
	if err != nil {
		s.t.Fatal(err)
	}
	var project struct {
		ID int `json:"id"`
	}
	s.post(http.StatusCreated, "/api/projects", string(encoded), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	var created struct {
		ID int `json:"id"`
	}
	s.post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "", &created)
	return created.ID
}

func (s stack) terminalOn(machine fakeoutpost.Machine) (terminalID int) {
	s.t.Helper()
	return s.terminalOfProject(map[string]any{"name": "website-" + machine.Name, "machine_id": machine.ID, "remote_dir": "~/website"})
}

func (s stack) enroll(name string) fakeoutpost.Machine {
	s.t.Helper()
	return fakeoutpost.Enroll(s.t, s.server, s.cookies, name)
}

func (s stack) connect(machine fakeoutpost.Machine) *fakeoutpost.Outpost {
	s.t.Helper()
	return fakeoutpost.Connect(s.t, s.endpoint, machine)
}

func dropPath(terminalID int) string {
	return fmt.Sprintf("/api/terminals/%d/drop", terminalID)
}

func (s stack) upload(terminalID int, name string, content []byte) apitest.Answer {
	s.t.Helper()
	return s.server.SendFile(dropPath(terminalID), "file", name, content, s.cookies...)
}

func (s stack) drop(terminalID int) (dropID string) {
	s.t.Helper()
	answer := s.upload(terminalID, uploadedName, []byte(uploadedContent))
	if answer.Status != http.StatusAccepted {
		s.t.Fatalf("drop: status = %d, body = %s; want 202", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.t, http.MethodPost, "/api/terminals/{terminal_id}/drop", answer)
	var accepted struct {
		DropID string `json:"drop_id"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &accepted); err != nil {
		s.t.Fatal(err)
	}
	return accepted.DropID
}

func nextDrop(t *testing.T, outpost *fakeoutpost.Outpost) wire.Drop {
	t.Helper()
	message := outpost.Next()
	drop, isDrop := message.(wire.Drop)
	if !isDrop {
		t.Fatalf("the Outpost got %#v; want a drop", message)
	}
	return drop
}

type polledDrop struct {
	State      string `json:"state"`
	TerminalID int    `json:"terminal_id"`
	Path       string `json:"path"`
	Error      string `json:"error"`
	UpdatedAt  string `json:"updated_at"`
}

func (s stack) polledDrops() map[string]polledDrop {
	s.t.Helper()
	answer := s.server.Get("/api/status", s.cookies...)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("GET /api/status: status = %d, body = %s", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.t, http.MethodGet, "/api/status", answer)
	var status struct {
		Drops map[string]polledDrop `json:"drops"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatal(err)
	}
	return status.Drops
}

func (s stack) waitUntilDrop(dropID, wantState string) polledDrop {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if polled, listed := s.polledDrops()[dropID]; listed && polled.State == wantState {
			return polled
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("timed out waiting until drop %s is %s; the poll holds %+v", dropID, wantState, s.polledDrops())
	return polledDrop{}
}

func (s stack) waitUntilItsPongWasHandled(machine fakeoutpost.Machine, outpost *fakeoutpost.Outpost) {
	s.t.Helper()
	outpost.Send(wire.Pong{TS: json.RawMessage("1")})
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		var machines []struct {
			ID    int      `json:"id"`
			RTTMs *float64 `json:"rtt_ms"`
		}
		if err := json.Unmarshal([]byte(s.server.Get("/api/machines", s.cookies...).Body), &machines); err != nil {
			s.t.Fatal(err)
		}
		for _, listed := range machines {
			if listed.ID == machine.ID && listed.RTTMs != nil {
				return
			}
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("timed out waiting until machine %d had its pong handled", machine.ID)
}

func (s stack) fetchStatus(dropID, credential string) int {
	s.t.Helper()
	response := s.fetch(dropID, credential)
	_ = response.Body.Close()
	return response.StatusCode
}

func (s stack) fetch(dropID, credential string) *http.Response {
	s.t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/outpost/drops/"+dropID, nil)
	if credential != "" {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	recorder := httptest.NewRecorder()
	s.server.Handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func bodyOf(t *testing.T, response *http.Response) string {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func (s stack) spooledFiles() []string {
	s.t.Helper()
	entries, err := os.ReadDir(filepath.Join(s.dataDirectory, spoolFolder))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		s.t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

type typedIntoThePTY struct {
	lock  sync.Mutex
	typed []byte
}

func (pty *typedIntoThePTY) Spawn(terminal.SpawnRequest) {}
func (pty *typedIntoThePTY) Resize(int, int)             {}
func (pty *typedIntoThePTY) PauseReading()               {}
func (pty *typedIntoThePTY) ResumeReading()              {}
func (pty *typedIntoThePTY) Kill()                       {}

func (pty *typedIntoThePTY) Write(data []byte) {
	pty.lock.Lock()
	defer pty.lock.Unlock()
	pty.typed = append(pty.typed, data...)
}

func (pty *typedIntoThePTY) text() string {
	pty.lock.Lock()
	defer pty.lock.Unlock()
	return string(pty.typed)
}

func (s stack) liveShellOf(terminalID int) *typedIntoThePTY {
	s.t.Helper()
	pty := &typedIntoThePTY{}
	runtime := s.terminals.GetOrCreate(terminalID)
	opener := runtime.Attach(func(terminal.Frame) error { return nil })
	defer runtime.Detach(opener)
	runtime.Start(pty, "~/website", nil)
	runtime.FinishSpawn(true, "")
	return pty
}

func (pty *typedIntoThePTY) textOnceTyped(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	for time.Now().Before(deadline) {
		if typed := pty.text(); typed != "" {
			return typed
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	t.Fatal("timed out waiting for the path to be typed into the Terminal")
	return ""
}
