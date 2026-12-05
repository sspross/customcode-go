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

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/filedrop"
	"github.com/sspross/customcode-go/internal/httpserver"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/waittest"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	uploadedName    = "Screen Shot.PNG"
	uploadedContent = "IMGBYTES"
	spoolFolder     = "drops"
)

type stack struct {
	fakeoutpost.Stack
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
		Stack:     fakeoutpost.StackOver(t, server),
		terminals: terminals, dataDirectory: dataDirectory,
	}
}

func (s stack) terminalOfProject(projectBody map[string]any) (terminalID int) {
	s.T.Helper()
	encoded, err := json.Marshal(projectBody)
	if err != nil {
		s.T.Fatal(err)
	}
	var project struct {
		ID int `json:"id"`
	}
	s.Post(http.StatusCreated, "/api/projects", string(encoded), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.Post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	var created struct {
		ID int `json:"id"`
	}
	s.Post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "", &created)
	return created.ID
}

func (s stack) terminalOn(machine fakeoutpost.Machine) (terminalID int) {
	s.T.Helper()
	return s.terminalOfProject(map[string]any{"name": "website-" + machine.Name, "machine_id": machine.ID, "remote_dir": "~/website"})
}

func dropPath(terminalID int) string {
	return fmt.Sprintf("/api/terminals/%d/drop", terminalID)
}

func (s stack) upload(terminalID int, name string, content []byte) apitest.Answer {
	s.T.Helper()
	return s.Server.SendFile(dropPath(terminalID), "file", name, content, s.Cookies...)
}

func (s stack) drop(terminalID int) (dropID string) {
	s.T.Helper()
	answer := s.upload(terminalID, uploadedName, []byte(uploadedContent))
	if answer.Status != http.StatusAccepted {
		s.T.Fatalf("drop: status = %d, body = %s; want 202", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.T, http.MethodPost, "/api/terminals/{terminal_id}/drop", answer)
	var accepted struct {
		DropID string `json:"drop_id"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &accepted); err != nil {
		s.T.Fatal(err)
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
	s.T.Helper()
	answer := s.Server.Get("/api/status", s.Cookies...)
	if answer.Status != http.StatusOK {
		s.T.Fatalf("GET /api/status: status = %d, body = %s", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.T, http.MethodGet, "/api/status", answer)
	var status struct {
		Drops map[string]polledDrop `json:"drops"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.T.Fatal(err)
	}
	return status.Drops
}

func (s stack) waitUntilDrop(dropID, wantState string) polledDrop {
	s.T.Helper()
	var polled polledDrop
	s.WaitUntil(fmt.Sprintf("drop %s is %s", dropID, wantState), func() bool {
		var listed bool
		polled, listed = s.polledDrops()[dropID]
		return listed && polled.State == wantState
	})
	return polled
}

func (s stack) fetchStatus(dropID, credential string) int {
	s.T.Helper()
	response := s.fetch(dropID, credential)
	_ = response.Body.Close()
	return response.StatusCode
}

func (s stack) fetch(dropID, credential string) *http.Response {
	s.T.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/outpost/drops/"+dropID, nil)
	if credential != "" {
		request.Header.Set("Authorization", "Bearer "+credential)
	}
	recorder := httptest.NewRecorder()
	s.Server.Handler.ServeHTTP(recorder, request)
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
	s.T.Helper()
	entries, err := os.ReadDir(filepath.Join(s.dataDirectory, spoolFolder))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		s.T.Fatal(err)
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
	s.T.Helper()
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
	typed := ""
	waittest.Until(t, "the path is typed into the Terminal", func() bool {
		typed = pty.text()
		return typed != ""
	})
	return typed
}
