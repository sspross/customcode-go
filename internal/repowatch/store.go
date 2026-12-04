package repowatch

import (
	"sync"
	"time"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	gitIntervalSeconds    = 10
	githubIntervalSeconds = 60
	pendingRetrySeconds   = 90

	stateUnsupported = "unsupported"
	stateError       = "error"
	stateOK          = "ok"
	statePending     = "pending"

	collectorFailed = "the repo status collector failed"
)

type Asking struct {
	ProjectID       int
	MachineID       int
	RequestID       string
	OutpostOutdated bool
}

type Claim struct {
	Due           bool
	IncludeGitHub bool
}

type pendingRequest struct {
	id            string
	machineID     int
	sentAt        time.Time
	includeGitHub bool
}

type reading struct {
	git             *api.RepoGitOut
	github          *api.RepoGithubOut
	absoluteDir     *string
	gitFetchedAt    *time.Time
	githubFetchedAt *time.Time
	failure         string
	unsupported     bool
	pending         *pendingRequest
}

type Store struct {
	lock      sync.Mutex
	ofProject map[int]*reading
}

func NewStore() *Store {
	return &Store{ofProject: map[int]*reading{}}
}

func (store *Store) ClaimDue(asking Asking, now time.Time) Claim {
	store.lock.Lock()
	defer store.lock.Unlock()
	held, known := store.ofProject[asking.ProjectID]
	if !known {
		held = &reading{}
		store.ofProject[asking.ProjectID] = held
	}
	if held.pending != nil {
		if now.Sub(held.pending.sentAt) < pendingRetrySeconds*time.Second {
			return Claim{}
		}
		if asking.OutpostOutdated && held.neverAnswered() {
			held.unsupported = true
		}
	}
	gitDue := isDue(held.gitFetchedAt, gitIntervalSeconds, now)
	githubDue := isDue(held.githubFetchedAt, githubIntervalSeconds, now)
	if !gitDue && !githubDue {
		return Claim{}
	}
	held.pending = &pendingRequest{id: asking.RequestID, machineID: asking.MachineID, sentAt: now, includeGitHub: githubDue}
	return Claim{Due: true, IncludeGitHub: githubDue}
}

func (store *Store) ClaimRefresh(asking Asking, now time.Time) {
	store.lock.Lock()
	defer store.lock.Unlock()
	held, known := store.ofProject[asking.ProjectID]
	if !known {
		held = &reading{}
		store.ofProject[asking.ProjectID] = held
	}
	held.pending = &pendingRequest{id: asking.RequestID, machineID: asking.MachineID, sentAt: now, includeGitHub: true}
}

func (store *Store) Record(machineID int, result wire.RepoStatusResult, now time.Time) {
	store.lock.Lock()
	defer store.lock.Unlock()
	for _, held := range store.ofProject {
		if held.pending == nil || held.pending.id != result.RequestID || held.pending.machineID != machineID {
			continue
		}
		askedForGitHub := held.pending.includeGitHub
		held.pending = nil
		held.unsupported = false
		held.gitFetchedAt = &now
		if askedForGitHub {
			held.githubFetchedAt = &now
		}
		if !result.OK {
			held.failure = result.Error
			if held.failure == "" {
				held.failure = collectorFailed
			}
			return
		}
		held.failure = ""
		held.git = gitOut(result.Git)
		held.absoluteDir = nil
		if result.AbsoluteDir != "" {
			held.absoluteDir = &result.AbsoluteDir
		}
		if askedForGitHub || result.GitHub != nil {
			held.github = githubOut(result.GitHub)
		}
		return
	}
}

func (store *Store) DropPendingOf(machineID int) {
	store.lock.Lock()
	defer store.lock.Unlock()
	for _, held := range store.ofProject {
		if held.pending != nil && held.pending.machineID == machineID {
			held.pending = nil
		}
	}
}

func (store *Store) Forget(projectID int) {
	store.lock.Lock()
	defer store.lock.Unlock()
	delete(store.ofProject, projectID)
}

func (store *Store) Statuses() map[int]api.RepoStatusOut {
	store.lock.Lock()
	defer store.lock.Unlock()
	statuses := make(map[int]api.RepoStatusOut, len(store.ofProject))
	for projectID, held := range store.ofProject {
		failure := held.failure
		status := api.RepoStatusOut{
			State:           held.state(),
			Error:           &failure,
			Git:             held.git,
			Github:          held.github,
			AbsoluteDir:     held.absoluteDir,
			GitFetchedAt:    held.gitFetchedAt,
			GithubFetchedAt: held.githubFetchedAt,
		}
		statuses[projectID] = status
	}
	return statuses
}

func (held *reading) neverAnswered() bool {
	return held.failure == "" && held.gitFetchedAt == nil && held.githubFetchedAt == nil
}

func (held *reading) state() string {
	switch {
	case held.unsupported:
		return stateUnsupported
	case held.failure != "":
		return stateError
	case held.gitFetchedAt != nil:
		return stateOK
	default:
		return statePending
	}
}

func isDue(fetchedAt *time.Time, intervalSeconds int, now time.Time) bool {
	return fetchedAt == nil || now.Sub(*fetchedAt) >= time.Duration(intervalSeconds)*time.Second
}

func gitOut(git *wire.RepoGit) *api.RepoGitOut {
	if git == nil {
		return nil
	}
	out := &api.RepoGitOut{
		IsRepo:        git.IsRepo,
		Branch:        git.Branch,
		Head:          git.Head,
		DefaultBranch: git.DefaultBranch,
		RemoteURL:     git.RemoteURL,
		GithubRepo:    git.GitHubRepo,
	}
	if git.Uncommitted != nil {
		out.Uncommitted = &api.RepoUncommittedOut{
			Files: git.Uncommitted.Files, Additions: git.Uncommitted.Additions,
			Deletions: git.Uncommitted.Deletions, Untracked: git.Uncommitted.Untracked,
		}
	}
	if git.VsDefault != nil {
		out.VsDefault = &api.RepoVsDefaultOut{
			Files: git.VsDefault.Files, Additions: git.VsDefault.Additions, Deletions: git.VsDefault.Deletions,
			Ahead: git.VsDefault.Ahead, Behind: git.VsDefault.Behind,
		}
	}
	return out
}

func githubOut(github *wire.RepoGitHub) *api.RepoGithubOut {
	if github == nil {
		return nil
	}
	out := &api.RepoGithubOut{
		State:      github.State,
		Error:      &github.Error,
		RepoURL:    github.RepoURL,
		OpenPrs:    github.OpenPRs,
		OpenIssues: github.OpenIssues,
	}
	if github.PR != nil {
		out.Pr = &api.RepoPrOut{
			Number: github.PR.Number, Title: github.PR.Title, State: github.PR.State,
			URL: github.PR.URL, Checks: github.PR.Checks,
		}
	}
	return out
}
