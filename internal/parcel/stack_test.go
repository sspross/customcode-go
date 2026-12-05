package parcel_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/parcel"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	uploadPath   = "/api/parcels"
	fileField    = "file"
	spoolFolder  = "parcels"
	uploadedName = "Build Log.TXT"
	servedName   = "build-log.txt"
	uploadedText = "line one\nline two\n"
)

type stack struct {
	fakeoutpost.Stack
	tokens        *terminaltoken.Index
	dataDirectory string
}

type place struct {
	projectID  int
	terminalID int
	token      string
}

type accepted struct {
	ParcelID  string `json:"parcel_id"`
	Filename  string `json:"filename"`
	SizeBytes int    `json:"size_bytes"`
}

type polledParcel struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	SizeBytes  int       `json:"size_bytes"`
	ProjectID  int       `json:"project_id"`
	TerminalID int       `json:"terminal_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func newStack(t *testing.T) stack {
	t.Helper()
	tokens := terminaltoken.NewIndex()
	var dataDirectory string
	server := apitest.NewServerWith(t, func(dependencies *httpserver.Dependencies) {
		dependencies.TerminalTokens = tokens
		dataDirectory = dependencies.DataDirectory
	})
	return stack{Stack: fakeoutpost.Stack{T: t, Server: server, Cookies: server.LogIn(t)}, tokens: tokens, dataDirectory: dataDirectory}
}

func (s stack) restarted() stack {
	s.T.Helper()
	tokens := terminaltoken.NewIndex()
	server := s.Server.RestartedWith(s.T, httpserver.Dependencies{
		URL: apitest.ServerURL, TerminalTokens: tokens, DataDirectory: s.dataDirectory,
	})
	return stack{Stack: fakeoutpost.Stack{T: s.T, Server: server, Cookies: s.Cookies}, tokens: tokens, dataDirectory: s.dataDirectory}
}

func (s stack) spawnedTerminal(projectName string) place {
	s.T.Helper()
	var project struct {
		ID int `json:"id"`
	}
	machine := s.Enroll("machine-of-" + projectName)
	s.Post(http.StatusCreated, "/api/projects",
		fmt.Sprintf(`{"name":%q,"machine_id":%d,"remote_dir":"~/%s"}`, projectName, machine.ID, projectName), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.Post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	var created struct {
		ID int `json:"id"`
	}
	s.Post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "", &created)
	token, err := terminaltoken.Of(context.Background(), s.Server.Store, created.ID)
	if err != nil {
		s.T.Fatal(err)
	}
	s.tokens.Register(created.ID, token)
	return place{projectID: project.ID, terminalID: created.ID, token: token}
}

func (s stack) upload(token, name string, content []byte) apitest.Answer {
	s.T.Helper()
	return s.Server.SendFileWithHeaders(uploadPath, fileField, name, content, tokenHeader(token))
}

func tokenHeader(token string) []apitest.Header {
	if token == "" {
		return nil
	}
	return []apitest.Header{{Name: terminaltoken.Header, Value: token}}
}

func (s stack) spoolFileMode() os.FileMode {
	s.T.Helper()
	spooled := s.spooledFiles()
	if len(spooled) != 1 {
		s.T.Fatalf("the spool holds %q; want one file", spooled)
	}
	info, err := os.Stat(filepath.Join(s.dataDirectory, spoolFolder, spooled[0]))
	if err != nil {
		s.T.Fatal(err)
	}
	return info.Mode().Perm()
}

func (s stack) mailed(from place, name, content string) accepted {
	s.T.Helper()
	answer := s.upload(from.token, name, []byte(content))
	if answer.Status != http.StatusCreated {
		s.T.Fatalf("POST %s: status = %d, body = %s; want 201", uploadPath, answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.T, http.MethodPost, uploadPath, answer)
	var parcel accepted
	if err := json.Unmarshal([]byte(answer.Body), &parcel); err != nil {
		s.T.Fatal(err)
	}
	return parcel
}

func (s stack) polledParcels() map[string]polledParcel {
	s.T.Helper()
	answer := s.Server.Get("/api/status", s.Cookies...)
	if answer.Status != http.StatusOK {
		s.T.Fatalf("GET /api/status: status = %d, body = %s", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.T, http.MethodGet, "/api/status", answer)
	var status struct {
		Parcels map[string]polledParcel `json:"parcels"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.T.Fatal(err)
	}
	return status.Parcels
}

func downloadPath(parcelID string) string {
	return "/api/parcels/" + parcelID + "/download"
}

func (s stack) download(parcelID string) apitest.Answer {
	return s.Server.Get(downloadPath(parcelID), s.Cookies...)
}

func (s stack) dismiss(parcelID string, cookies ...*http.Cookie) apitest.Answer {
	return s.Server.Send(http.MethodDelete, "/api/parcels/"+parcelID, "", cookies...)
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

func detailOf(t *testing.T, answer apitest.Answer) string {
	t.Helper()
	var refusal struct {
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &refusal); err != nil {
		t.Fatalf("the answer %q is not a detail body: %v", answer.Body, err)
	}
	return refusal.Detail
}

type movedClock struct {
	current time.Time
}

func moveTheClock(t *testing.T) *movedClock {
	t.Helper()
	clock := &movedClock{current: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)}
	t.Cleanup(parcel.SetNow(func() time.Time { return clock.current }))
	return clock
}

func (clock *movedClock) advanceSeconds(seconds int) {
	clock.current = clock.current.Add(time.Duration(seconds) * time.Second)
}
