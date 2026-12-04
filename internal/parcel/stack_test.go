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
	t             *testing.T
	server        apitest.Server
	cookies       []*http.Cookie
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
	return stack{t: t, server: server, cookies: server.LogIn(t), tokens: tokens, dataDirectory: dataDirectory}
}

func (s stack) restarted() stack {
	s.t.Helper()
	tokens := terminaltoken.NewIndex()
	server := s.server.RestartedWith(s.t, httpserver.Dependencies{
		URL: apitest.ServerURL, TerminalTokens: tokens, DataDirectory: s.dataDirectory,
	})
	return stack{t: s.t, server: server, cookies: s.cookies, tokens: tokens, dataDirectory: s.dataDirectory}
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

func (s stack) spawnedTerminal(projectName string) place {
	s.t.Helper()
	var project struct {
		ID int `json:"id"`
	}
	machine := fakeoutpost.Enroll(s.t, s.server, s.cookies, "machine-of-"+projectName)
	s.post(http.StatusCreated, "/api/projects",
		fmt.Sprintf(`{"name":%q,"machine_id":%d,"remote_dir":"~/%s"}`, projectName, machine.ID, projectName), &project)
	var opened struct {
		SessionID int `json:"session_id"`
	}
	s.post(http.StatusOK, fmt.Sprintf("/api/projects/%d/open", project.ID), "", &opened)
	var created struct {
		ID int `json:"id"`
	}
	s.post(http.StatusCreated, fmt.Sprintf("/api/sessions/%d/terminals", opened.SessionID), "", &created)
	token, err := terminaltoken.Of(context.Background(), s.server.Store, created.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	s.tokens.Register(created.ID, token)
	return place{projectID: project.ID, terminalID: created.ID, token: token}
}

func (s stack) upload(token, name string, content []byte) apitest.Answer {
	s.t.Helper()
	return s.server.SendFileWithHeaders(uploadPath, fileField, name, content, tokenHeader(token))
}

func tokenHeader(token string) []apitest.Header {
	if token == "" {
		return nil
	}
	return []apitest.Header{{Name: terminaltoken.Header, Value: token}}
}

func (s stack) spoolFileMode() os.FileMode {
	s.t.Helper()
	spooled := s.spooledFiles()
	if len(spooled) != 1 {
		s.t.Fatalf("the spool holds %q; want one file", spooled)
	}
	info, err := os.Stat(filepath.Join(s.dataDirectory, spoolFolder, spooled[0]))
	if err != nil {
		s.t.Fatal(err)
	}
	return info.Mode().Perm()
}

func (s stack) mailed(from place, name, content string) accepted {
	s.t.Helper()
	answer := s.upload(from.token, name, []byte(content))
	if answer.Status != http.StatusCreated {
		s.t.Fatalf("POST %s: status = %d, body = %s; want 201", uploadPath, answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.t, http.MethodPost, uploadPath, answer)
	var parcel accepted
	if err := json.Unmarshal([]byte(answer.Body), &parcel); err != nil {
		s.t.Fatal(err)
	}
	return parcel
}

func (s stack) polledParcels() map[string]polledParcel {
	s.t.Helper()
	answer := s.server.Get("/api/status", s.cookies...)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("GET /api/status: status = %d, body = %s", answer.Status, answer.Body)
	}
	apitest.AssertFitsDocument(s.t, http.MethodGet, "/api/status", answer)
	var status struct {
		Parcels map[string]polledParcel `json:"parcels"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatal(err)
	}
	return status.Parcels
}

func downloadPath(parcelID string) string {
	return "/api/parcels/" + parcelID + "/download"
}

func (s stack) download(parcelID string) apitest.Answer {
	return s.server.Get(downloadPath(parcelID), s.cookies...)
}

func (s stack) dismiss(parcelID string, cookies ...*http.Cookie) apitest.Answer {
	return s.server.Send(http.MethodDelete, "/api/parcels/"+parcelID, "", cookies...)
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
