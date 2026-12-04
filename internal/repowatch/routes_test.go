package repowatch_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outposthub"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	"github.com/sspross/customcode-go/internal/repowatch"
	_ "github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	waitSeconds      = 5
	pollMilliseconds = 5
	refreshPath      = "/api/projects/%d/repo-status/refresh"
	documentedPath   = "/api/projects/{project_id}/repo-status/refresh"
)

type sharedClock struct {
	lock sync.Mutex
	now  time.Time
}

func (clock *sharedClock) read() time.Time {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	return clock.now
}

func (clock *sharedClock) advance(seconds int) {
	clock.lock.Lock()
	defer clock.lock.Unlock()
	clock.now = clock.now.Add(time.Duration(seconds) * time.Second)
}

type stack struct {
	t        *testing.T
	server   apitest.Server
	cookies  []*http.Cookie
	endpoint string
	clock    *sharedClock
}

func newStack(t *testing.T) stack {
	t.Helper()
	hub := outposthub.New()
	clock := &sharedClock{now: start}
	repowatch.UseClock(hub, clock.read)
	server := apitest.NewServerWithHub(t, apitest.ServerURL, hub)
	return stack{t: t, server: server, cookies: server.LogIn(t), endpoint: fakeoutpost.Listen(t, server), clock: clock}
}

func (s stack) projectOn(machineID *int, name string) int {
	s.t.Helper()
	body, err := json.Marshal(map[string]any{"name": name, "machine_id": machineID, "remote_dir": "~/" + name})
	if err != nil {
		s.t.Fatal(err)
	}
	answer := s.server.Send(http.MethodPost, "/api/projects", string(body), s.cookies...)
	if answer.Status != http.StatusCreated {
		s.t.Fatalf("POST /api/projects: status = %d, body = %s", answer.Status, answer.Body)
	}
	var created struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &created); err != nil {
		s.t.Fatal(err)
	}
	return created.ID
}

func (s stack) poll(target string) map[string]api.RepoStatusOut {
	s.t.Helper()
	answer := s.server.Get(target, s.cookies...)
	apitest.AssertFitsDocument(s.t, "GET", "/api/status", answer)
	var status struct {
		Repos map[string]api.RepoStatusOut `json:"repos"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &status); err != nil {
		s.t.Fatalf("GET %s answered %s: %v", target, answer.Body, err)
	}
	return status.Repos
}

func (s stack) pollWatching(projectID int) map[string]api.RepoStatusOut {
	s.t.Helper()
	return s.poll(fmt.Sprintf("/api/status?repo_project=%d", projectID))
}

func (s stack) waitUntilState(projectID int, want string) api.RepoStatusOut {
	s.t.Helper()
	deadline := time.Now().Add(waitSeconds * time.Second)
	var got api.RepoStatusOut
	for time.Now().Before(deadline) {
		got = s.poll("/api/status")[fmt.Sprint(projectID)]
		if got.State == want {
			return got
		}
		time.Sleep(pollMilliseconds * time.Millisecond)
	}
	s.t.Fatalf("repo status of project %d = %+v; want state %s", projectID, got, want)
	return got
}

func (s stack) refresh(projectID int) apitest.Answer {
	s.t.Helper()
	answer := s.server.Send(http.MethodPost, fmt.Sprintf(refreshPath, projectID), "", s.cookies...)
	if answer.Status == http.StatusAccepted {
		apitest.AssertFitsDocument(s.t, "POST", documentedPath, answer)
	}
	return answer
}

func nextRequest(t *testing.T, outpost *fakeoutpost.Outpost) wire.RepoStatus {
	t.Helper()
	request, isRequest := outpost.Next().(wire.RepoStatus)
	if !isRequest {
		t.Fatalf("the Outpost received %#v; want a repo_status request", request)
	}
	if len(request.RequestID) != 32 {
		t.Fatalf("request id = %q; want 32 hex digits", request.RequestID)
	}
	return request
}

func text(value string) *string { return &value }

func TestAPollWatchingAProjectAsksItsMachineAndShowsTheAnswer(t *testing.T) {
	s := newStack(t)
	machine := fakeoutpost.Enroll(t, s.server, s.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, s.endpoint, machine)
	projectID := s.projectOn(&machine.ID, "app")

	if repos := s.poll("/api/status"); len(repos) != 0 {
		t.Fatalf("repos of a poll that watches no Project = %+v; want none", repos)
	}
	if got := s.pollWatching(projectID)[fmt.Sprint(projectID)].State; got != "pending" {
		t.Fatalf("state right after the first request = %q; want pending", got)
	}
	request := nextRequest(t, outpost)
	if request.Dir != "~/app" || !request.IncludeGitHub {
		t.Fatalf("request = %+v; want the stored directory and both tiers", request)
	}
	s.pollWatching(projectID)

	openPRs, openIssues := 2, 5
	outpost.Send(wire.RepoStatusResult{
		RequestID: request.RequestID, OK: true, AbsoluteDir: "/home/dev/app",
		Git: &wire.RepoGit{
			IsRepo: true, Branch: text("main"), Head: text("abc1234"), DefaultBranch: text("main"),
			Uncommitted: &wire.RepoUncommitted{Files: 1, Additions: 2, Deletions: 3, Untracked: 4},
			VsDefault:   &wire.RepoVsDefault{Files: 5, Additions: 6, Deletions: 7, Ahead: 8, Behind: 9},
			RemoteURL:   text("https://github.com/acme/app.git"), GitHubRepo: text("acme/app"),
		},
		GitHub: &wire.RepoGitHub{
			State: wire.RepoGitHubOK, RepoURL: "https://github.com/acme/app", OpenPRs: &openPRs, OpenIssues: &openIssues,
			PR: &wire.RepoPullRequest{Number: 12, Title: "Add repo status", State: "OPEN", URL: "https://github.com/acme/app/pull/12", Checks: text(wire.RepoChecksPass)},
		},
	})
	got, err := json.Marshal(s.waitUntilState(projectID, "ok"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"state":"ok","error":"","git":{"is_repo":true,"branch":"main","head":"abc1234",` +
		`"uncommitted":{"files":1,"additions":2,"deletions":3,"untracked":4},"default_branch":"main",` +
		`"vs_default":{"files":5,"additions":6,"deletions":7,"ahead":8,"behind":9},` +
		`"remote_url":"https://github.com/acme/app.git","github_repo":"acme/app"},` +
		`"github":{"state":"ok","error":"","repo_url":"https://github.com/acme/app",` +
		`"pr":{"number":12,"title":"Add repo status","state":"OPEN","url":"https://github.com/acme/app/pull/12","checks":"pass"},` +
		`"open_prs":2,"open_issues":5},"absolute_dir":"/home/dev/app",` +
		`"git_fetched_at":"2026-03-01T12:00:00Z","github_fetched_at":"2026-03-01T12:00:00Z"}`
	if string(got) != want {
		t.Fatalf("repo status =\n%s\nwant\n%s", got, want)
	}

	s.clock.advance(10)
	s.pollWatching(projectID)
	if second := nextRequest(t, outpost); second.IncludeGitHub || second.RequestID == request.RequestID {
		t.Fatalf("second request = %+v; want a new one for the git tier only, and none while the first was pending", second)
	}
}

func TestARefreshAsksForBothTiersAtOnce(t *testing.T) {
	s := newStack(t)
	machine := fakeoutpost.Enroll(t, s.server, s.cookies, "laptop")
	outpost := fakeoutpost.Connect(t, s.endpoint, machine)
	projectID := s.projectOn(&machine.ID, "app")
	s.pollWatching(projectID)
	first := nextRequest(t, outpost)
	outpost.Send(wire.RepoStatusResult{RequestID: first.RequestID, OK: true, Git: &wire.RepoGit{IsRepo: false}})
	s.waitUntilState(projectID, "ok")

	if answer := s.refresh(projectID); answer.Status != http.StatusAccepted || answer.Body != "" {
		t.Fatalf("refresh = %d %q; want 202 without a body", answer.Status, answer.Body)
	}
	if refreshed := nextRequest(t, outpost); refreshed.Dir != "~/app" || !refreshed.IncludeGitHub {
		t.Fatalf("refresh request = %+v; want both tiers", refreshed)
	}
}

func TestARefreshOnADisconnectedOrUnlinkedMachineIs409(t *testing.T) {
	s := newStack(t)
	machine := fakeoutpost.Enroll(t, s.server, s.cookies, "laptop")
	want := `{"detail":"This Project's Machine is not connected. Its Outpost must be connected before the repo status can be refreshed."}` + "\n"
	for name, projectID := range map[string]int{
		"disconnected": s.projectOn(&machine.ID, "app"),
		"unlinked":     s.projectOn(nil, "notes"),
	} {
		if answer := s.refresh(projectID); answer.Status != http.StatusConflict || answer.Body != want {
			t.Fatalf("refresh of the %s Project = %d %s; want 409 %s", name, answer.Status, answer.Body, want)
		}
	}
	if repos := s.pollWatching(1); len(repos) != 0 {
		t.Fatalf("repos while the Machine is disconnected = %+v; want none", repos)
	}
}

func TestARefreshOfAnUnknownProjectIs404AndWithoutASession401(t *testing.T) {
	s := newStack(t)
	if answer := s.refresh(99); answer.Status != http.StatusNotFound {
		t.Fatalf("refresh of an unknown Project = %d %s; want 404", answer.Status, answer.Body)
	}
	if answer := s.server.Send(http.MethodPost, fmt.Sprintf(refreshPath, 1), ""); answer.Status != http.StatusUnauthorized {
		t.Fatalf("refresh without a session = %d; want 401", answer.Status)
	}
}

func TestAnOutdatedOutpostThatIgnoresTheRequestReadsUnsupportedNotAnError(t *testing.T) {
	s := newStack(t)
	machine := fakeoutpost.Enroll(t, s.server, s.cookies, "laptop")
	outpost := fakeoutpost.Dial(t, s.endpoint)
	outpost.Send(wire.Hello{Credential: machine.Credential, Hostname: machine.Name, Version: "0.0.1", OS: "linux", Arch: "amd64"})
	if _, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		t.Fatal("the hello was not answered with hello_ok")
	}
	projectID := s.projectOn(&machine.ID, "app")
	s.pollWatching(projectID)
	nextRequest(t, outpost)
	s.clock.advance(90)

	got := s.pollWatching(projectID)[fmt.Sprint(projectID)]
	if got.State != "unsupported" || got.Error == nil || *got.Error != "" {
		t.Fatalf("repo status = %+v; want unsupported without an error", got)
	}
}

func TestADeletedProjectLeavesThePoll(t *testing.T) {
	s := newStack(t)
	machine := fakeoutpost.Enroll(t, s.server, s.cookies, "laptop")
	fakeoutpost.Connect(t, s.endpoint, machine)
	projectID := s.projectOn(&machine.ID, "app")
	s.pollWatching(projectID)
	if answer := s.server.Send(http.MethodDelete, fmt.Sprintf("/api/projects/%d", projectID), "", s.cookies...); answer.Status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", answer.Status, answer.Body)
	}
	if repos := s.poll("/api/status"); len(repos) != 0 {
		t.Fatalf("repos after the Project was deleted = %+v; want none", repos)
	}
}
