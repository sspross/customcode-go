package repostatus_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	repoURL = "https://github.com/example/demo"

	authenticated = `[ "$1 $2" = "auth status" ] && exit 0` + "\n"
	noPullRequest = `[ "$1 $2" = "pr view" ] && { echo 'no pull requests found for branch "main"' >&2; exit 1; }` + "\n"
	searchCounts  = `case "$*" in
  *"type:pr state:open"*) echo '{"total_count": 3, "items": []}'; exit 0 ;;
  *"type:issue state:open"*) echo '{"total_count": 12, "items": []}'; exit 0 ;;
esac
`
)

func pullRequestWith(rollup string) string {
	return `[ "$1 $2" = "pr view" ] && { cat <<'JSON'
{"number": 7, "title": "Add the feature", "state": "OPEN", "url": "https://github.com/example/demo/pull/7", "statusCheckRollup": ` + rollup + `}
JSON
exit 0; }
`
}

func TestWithoutGHOnThePathTheGitHubPartSaysItIsMissing(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()

	github := machine.status(directory, true).GitHub

	want := wire.RepoGitHub{State: "gh_missing", RepoURL: repoURL}
	if github == nil || *github != want {
		t.Fatalf("github = %+v, want %+v", github, want)
	}
}

func TestGHIsFoundOnTheLoginShellPathNotTheProcessPath(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + searchCounts)
	collector := machine.collectorWith(func(options *options) {
		processEnvironment := options.Environ()
		options.Environ = func() []string { return append(processEnvironment, "PATH="+machine.system) }
		options.LoginPath = func(context.Context) string { return machine.tools + ":" + machine.system }
	})

	result := collector.Answer(context.Background(), wire.RepoStatus{RequestID: "request-1", Dir: directory, IncludeGitHub: true})

	if result.GitHub == nil || result.GitHub.State != "ok" {
		t.Fatalf("github = %+v; want gh found through the login-shell PATH", result.GitHub)
	}
}

func TestAGHThatIsNotLoggedInReadsUnauthenticated(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	calls := machine.gh(`[ "$1 $2" = "auth status" ] && { echo 'You are not logged into any GitHub hosts.' >&2; exit 1; }` + "\n" + searchCounts)

	github := machine.status(directory, true).GitHub

	want := wire.RepoGitHub{State: "gh_unauthenticated", RepoURL: repoURL}
	if github == nil || *github != want {
		t.Fatalf("github = %+v, want %+v", github, want)
	}
	if ran := linesOf(t, calls); len(ran) != 1 {
		t.Fatalf("gh ran %q; want only the auth check", ran)
	}
}

func TestTheGitHubPartIsLeftOutWhenTheRequestDoesNotAskForIt(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	calls := machine.gh(authenticated + noPullRequest + searchCounts)

	result := machine.status(directory, false)

	if result.GitHub != nil || value(result.Git.GitHubRepo) != "example/demo" {
		t.Fatalf("github = %+v, github_repo = %s; want no GitHub part for example/demo", result.GitHub, value(result.Git.GitHubRepo))
	}
	if _, err := os.Stat(calls); err == nil {
		t.Fatal("gh was run although the request did not include GitHub")
	}
}

func TestABranchWithoutAPullRequestStillGetsTheOpenCounts(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + searchCounts)

	github := machine.status(directory, true).GitHub

	if github.State != "ok" || github.Error != "" || github.PR != nil || count(github.OpenPRs) != 3 || count(github.OpenIssues) != 12 {
		t.Fatalf("github = %+v; want ok, no pull request, 3 open pull requests, 12 open issues", github)
	}
}

func TestThePullRequestOfTheBranchCarriesItsRolledUpChecks(t *testing.T) {
	rollups := map[string]string{
		`[{"conclusion": "SUCCESS", "status": "COMPLETED"}, {"conclusion": "failure", "status": "COMPLETED"}, {"status": "IN_PROGRESS"}]`: "fail",
		`[{"state": "ERROR"}, {"conclusion": "SUCCESS"}]`: "fail",
		`[{"conclusion": "CANCELLED"}]`:                   "fail",
		`[{"conclusion": "TIMED_OUT"}]`:                   "fail",
		`[{"conclusion": "SUCCESS", "status": "COMPLETED"}, {"conclusion": "", "status": "IN_PROGRESS"}]`: "pending",
		`[{"status": "QUEUED"}]`:                       "pending",
		`[{"state": "PENDING"}, {"state": "SUCCESS"}]`: "pending",
		`[{"state": "EXPECTED"}]`:                      "pending",
		`[{"conclusion": "SUCCESS", "status": "COMPLETED"}, {"conclusion": "SKIPPED", "status": "COMPLETED"}]`: "pass",
		`[{"conclusion": "NEUTRAL", "status": "COMPLETED"}]`:                                                   "pass",
		`[{"state": "SUCCESS"}]`:               "pass",
		`[]`:                                   "<null>",
		`[{"conclusion": "STALE"}, "text", 4]`: "<null>",
		`null`:                                 "<null>",
	}
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	for rollup, want := range rollups {
		machine.gh(authenticated + pullRequestWith(rollup) + searchCounts)

		github := machine.status(directory, true).GitHub

		if github.State != "ok" || github.PR == nil {
			t.Fatalf("rollup %s: github = %+v; want a pull request", rollup, github)
		}
		pullRequest := *github.PR
		if pullRequest.Number != 7 || pullRequest.Title != "Add the feature" || pullRequest.State != "OPEN" || pullRequest.URL != repoURL+"/pull/7" {
			t.Fatalf("pr = %+v", pullRequest)
		}
		if value(pullRequest.Checks) != want {
			t.Errorf("rollup %s: checks = %s, want %s", rollup, value(pullRequest.Checks), want)
		}
	}
}

func TestAPullRequestAnswerThatIsNoObjectLeavesThePullRequestOut(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	for _, printed := range []string{"{}", "not json", "[]"} {
		machine.gh(authenticated + `[ "$1 $2" = "pr view" ] && { echo '` + printed + `'; exit 0; }` + "\n" + searchCounts)

		github := machine.status(directory, true).GitHub

		if github.State != "ok" || github.PR != nil {
			t.Errorf("pr view printed %s: github = %+v; want ok without a pull request", printed, github)
		}
	}
}

func TestAFailingSearchTurnsTheGitHubPartIntoAnErrorWithItsStderr(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + `case "$*" in
  *"type:pr state:open"*) echo '{"total_count": 3}'; exit 0 ;;
  *"type:issue state:open"*) echo '  gh: API rate limit exceeded (HTTP 403)' >&2; exit 1 ;;
esac
`)

	github := machine.status(directory, true).GitHub

	if github.State != "error" || github.Error != "gh: API rate limit exceeded (HTTP 403)" {
		t.Fatalf("state = %q, error = %q; want error with gh's stderr", github.State, github.Error)
	}
	if count(github.OpenPRs) != 3 || github.OpenIssues != nil || github.RepoURL != repoURL {
		t.Fatalf("github = %+v; want the count that worked and null for the one that failed", github)
	}
}

func TestASearchAnswerWithoutACountLeavesTheCountNull(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + `case "$*" in
  *"type:pr state:open"*) echo 'not json'; exit 0 ;;
  *"type:issue state:open"*) echo '{"total_count": "many"}'; exit 0 ;;
esac
`)

	github := machine.status(directory, true).GitHub

	if github.State != "ok" || github.OpenPRs != nil || github.OpenIssues != nil {
		t.Fatalf("github = %+v; want ok with both counts null", github)
	}
}

func TestASearchThatHangsIsCutOffAndReportedAsNotRun(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	machine.gh(authenticated + noPullRequest + "sleep 30\n")

	result := machine.quickGitHubCollector().Answer(context.Background(), wire.RepoStatus{RequestID: "request-1", Dir: directory, IncludeGitHub: true})

	if result.GitHub == nil || result.GitHub.State != "error" || result.GitHub.Error != "gh api search/issues (type:issue) failed to run" {
		t.Fatalf("github = %+v; want an error that says the search did not run", result.GitHub)
	}
}

func TestGHRunsInTheProjectDirectoryWithTheFixedArguments(t *testing.T) {
	machine := newMachine(t)
	directory := machine.cloneOfGitHub()
	workingDirectory := filepath.Join(t.TempDir(), "cwd")
	calls := machine.gh("pwd > " + workingDirectory + "\n" + authenticated + noPullRequest + searchCounts)

	machine.status(directory, true)

	want := []string{
		"auth status",
		"pr view --json number,title,state,url,statusCheckRollup",
		"api -X GET search/issues -f q=repo:example/demo type:pr state:open -F per_page=1",
		"api -X GET search/issues -f q=repo:example/demo type:issue state:open -F per_page=1",
	}
	if ran := linesOf(t, calls); strings.Join(ran, "\n") != strings.Join(want, "\n") {
		t.Fatalf("gh ran\n%s\nwant\n%s", strings.Join(ran, "\n"), strings.Join(want, "\n"))
	}
	if ranIn := linesOf(t, workingDirectory); len(ranIn) != 1 || !sameDirectory(t, ranIn[0], directory) {
		t.Fatalf("gh ran in %q, want %s", ranIn, directory)
	}
}

func linesOf(t *testing.T, path string) []string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func sameDirectory(t *testing.T, one, other string) bool {
	t.Helper()
	resolvedOne, err := filepath.EvalSymlinks(one)
	if err != nil {
		t.Fatal(err)
	}
	resolvedOther, err := filepath.EvalSymlinks(other)
	if err != nil {
		t.Fatal(err)
	}
	return resolvedOne == resolvedOther
}
