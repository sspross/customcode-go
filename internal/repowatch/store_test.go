package repowatch_test

import (
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/repowatch"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	projectID = 7
	machineID = 3
)

var start = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

type fakeClock struct {
	now time.Time
}

func (clock *fakeClock) advance(seconds int) time.Time {
	clock.now = clock.now.Add(time.Duration(seconds) * time.Second)
	return clock.now
}

type asked struct {
	t      *testing.T
	store  *repowatch.Store
	clock  *fakeClock
	nextID int
}

func newAsked(t *testing.T) *asked {
	t.Helper()
	return &asked{t: t, store: repowatch.NewStore(), clock: &fakeClock{now: start}}
}

func (a *asked) requestID() string {
	a.nextID++
	return "request-" + string(rune('a'+a.nextID-1))
}

func (a *asked) claim(outpostOutdated bool) (requestID string, claim repowatch.Claim) {
	a.t.Helper()
	requestID = a.requestID()
	return requestID, a.store.ClaimDue(repowatch.Asking{
		ProjectID: projectID, MachineID: machineID, RequestID: requestID, OutpostOutdated: outpostOutdated,
	}, a.clock.now)
}

func (a *asked) wantClaim(want repowatch.Claim) (requestID string) {
	a.t.Helper()
	requestID, got := a.claim(false)
	if got != want {
		a.t.Fatalf("claim at +%s = %+v; want %+v", a.clock.now.Sub(start), got, want)
	}
	return requestID
}

func (a *asked) answer(requestID string) {
	a.t.Helper()
	a.store.Record(machineID, wire.RepoStatusResult{
		RequestID: requestID, OK: true, AbsoluteDir: "/home/dev/app", Git: &wire.RepoGit{IsRepo: true},
	}, a.clock.now)
}

func (a *asked) state() string {
	a.t.Helper()
	status, known := a.store.Statuses()[projectID]
	if !known {
		return "absent"
	}
	return status.State
}

var (
	nothingDue = repowatch.Claim{}
	gitOnly    = repowatch.Claim{Due: true}
	bothTiers  = repowatch.Claim{Due: true, IncludeGitHub: true}
)

func TestAProjectNeverAskedAboutIsDueInBothTiers(t *testing.T) {
	a := newAsked(t)
	a.wantClaim(bothTiers)
	if got := a.state(); got != "pending" {
		t.Fatalf("state after the first request = %q; want pending", got)
	}
}

func TestTheGitTierIsDueEveryTenSecondsAndTheGitHubTierEverySixty(t *testing.T) {
	a := newAsked(t)
	a.answer(a.wantClaim(bothTiers))
	a.clock.advance(9)
	a.wantClaim(nothingDue)
	for elapsedSeconds := 10; elapsedSeconds < 60; elapsedSeconds += 10 {
		a.clock.advance(1)
		a.answer(a.wantClaim(gitOnly))
		a.clock.advance(9)
		a.wantClaim(nothingDue)
	}
	a.clock.advance(1)
	a.answer(a.wantClaim(bothTiers))
	a.clock.advance(10)
	a.wantClaim(gitOnly)
}

func TestNothingIsAskedWhileARequestIsPending(t *testing.T) {
	a := newAsked(t)
	a.wantClaim(bothTiers)
	for range 8 {
		a.clock.advance(11)
		a.wantClaim(nothingDue)
	}
	a.clock.advance(2)
	a.wantClaim(bothTiers)
}

func TestAnOutdatedOutpostThatNeverAnswersIsUnsupportedAndNoError(t *testing.T) {
	a := newAsked(t)
	if _, claim := a.claim(true); claim != bothTiers {
		t.Fatalf("first claim = %+v; want both tiers", claim)
	}
	a.clock.advance(89)
	a.claim(true)
	if got := a.state(); got != "pending" {
		t.Fatalf("state after 89 seconds = %q; want pending", got)
	}
	a.clock.advance(1)
	if _, claim := a.claim(true); claim != bothTiers {
		t.Fatalf("claim after 90 seconds = %+v; want both tiers again", claim)
	}
	status := a.store.Statuses()[projectID]
	if status.State != "unsupported" || status.Error == nil || *status.Error != "" {
		t.Fatalf("status = %+v; want unsupported without an error", status)
	}
}

func TestACurrentOutpostThatDoesNotAnswerStaysPending(t *testing.T) {
	a := newAsked(t)
	a.wantClaim(bothTiers)
	a.clock.advance(90)
	a.wantClaim(bothTiers)
	if got := a.state(); got != "pending" {
		t.Fatalf("state = %q; want pending", got)
	}
}

func TestAnAnswerEndsUnsupported(t *testing.T) {
	a := newAsked(t)
	a.claim(true)
	a.clock.advance(90)
	requestID, _ := a.claim(true)
	a.answer(requestID)
	if got := a.state(); got != "ok" {
		t.Fatalf("state = %q; want ok", got)
	}
}

func TestTheGitHubPartIsKeptWhenTheRequestDidNotAskForIt(t *testing.T) {
	a := newAsked(t)
	first := a.wantClaim(bothTiers)
	openPRs := 4
	a.store.Record(machineID, wire.RepoStatusResult{
		RequestID: first, OK: true, AbsoluteDir: "/home/dev/app", Git: &wire.RepoGit{IsRepo: true},
		GitHub: &wire.RepoGitHub{State: wire.RepoGitHubOK, RepoURL: "https://github.com/acme/app", OpenPRs: &openPRs},
	}, a.clock.now)
	githubFetchedAt := a.clock.now
	a.clock.advance(10)
	a.answer(a.wantClaim(gitOnly))
	status := a.store.Statuses()[projectID]
	if status.Github == nil || status.Github.OpenPrs == nil || *status.Github.OpenPrs != 4 {
		t.Fatalf("github = %+v; want the earlier reading with 4 open pull requests", status.Github)
	}
	if status.GithubFetchedAt == nil || !status.GithubFetchedAt.Equal(githubFetchedAt) {
		t.Fatalf("github_fetched_at = %v; want %v", status.GithubFetchedAt, githubFetchedAt)
	}
	if status.GitFetchedAt == nil || !status.GitFetchedAt.Equal(a.clock.now) {
		t.Fatalf("git_fetched_at = %v; want %v", status.GitFetchedAt, a.clock.now)
	}
}

func TestARefusedRequestIsAnErrorThatIsNotRetriedAtOnce(t *testing.T) {
	a := newAsked(t)
	requestID := a.wantClaim(bothTiers)
	a.store.Record(machineID, wire.RepoStatusResult{RequestID: requestID, Error: "the directory is not an absolute path"}, a.clock.now)
	status := a.store.Statuses()[projectID]
	if status.State != "error" || status.Error == nil || *status.Error != "the directory is not an absolute path" {
		t.Fatalf("status = %+v; want the error of the Outpost", status)
	}
	a.clock.advance(9)
	a.wantClaim(nothingDue)
	a.clock.advance(1)
	a.answer(a.wantClaim(gitOnly))
	if got := a.state(); got != "ok" {
		t.Fatalf("state after a later answer = %q; want ok", got)
	}
}

func TestAnAnswerToAnotherRequestOrFromAnotherMachineIsDropped(t *testing.T) {
	a := newAsked(t)
	requestID := a.wantClaim(bothTiers)
	a.answer("request-unknown")
	a.store.Record(machineID+1, wire.RepoStatusResult{RequestID: requestID, OK: true, Git: &wire.RepoGit{IsRepo: true}}, a.clock.now)
	if got := a.state(); got != "pending" {
		t.Fatalf("state = %q; want pending", got)
	}
}

func TestARefreshAsksForBothTiersWhateverIsDueOrPending(t *testing.T) {
	a := newAsked(t)
	a.answer(a.wantClaim(bothTiers))
	a.clock.advance(1)
	a.wantClaim(nothingDue)
	a.store.ClaimRefresh(repowatch.Asking{ProjectID: projectID, MachineID: machineID, RequestID: "refresh"}, a.clock.now)
	a.wantClaim(nothingDue)
	a.store.Record(machineID, wire.RepoStatusResult{
		RequestID: "refresh", OK: true, Git: &wire.RepoGit{IsRepo: true},
		GitHub: &wire.RepoGitHub{State: wire.RepoGitHubMissing, RepoURL: "https://github.com/acme/app"},
	}, a.clock.now)
	status := a.store.Statuses()[projectID]
	if status.Github == nil || status.Github.State != "gh_missing" {
		t.Fatalf("github = %+v; want the reading of the refresh", status.Github)
	}
	if status.GithubFetchedAt == nil || !status.GithubFetchedAt.Equal(a.clock.now) {
		t.Fatalf("github_fetched_at = %v; want %v", status.GithubFetchedAt, a.clock.now)
	}
}

func TestAMachineThatDisconnectsLeavesNoRequestPendingAndKeepsItsReading(t *testing.T) {
	a := newAsked(t)
	a.answer(a.wantClaim(bothTiers))
	a.clock.advance(10)
	a.wantClaim(gitOnly)
	a.store.DropPendingOf(machineID)
	a.wantClaim(gitOnly)
	if got := a.state(); got != "ok" {
		t.Fatalf("state = %q; want the kept reading", got)
	}
}

func TestAForgottenProjectHasNoStatus(t *testing.T) {
	a := newAsked(t)
	a.answer(a.wantClaim(bothTiers))
	a.store.Forget(projectID)
	if got := a.state(); got != "absent" {
		t.Fatalf("state = %q; want absent", got)
	}
}
