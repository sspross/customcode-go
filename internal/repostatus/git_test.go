package repostatus_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestADirectoryOutsideAnyRepositoryIsNoRepo(t *testing.T) {
	machine := newMachine(t)

	result := machine.status(machine.home, true)

	if result.Git.IsRepo || result.Git.Uncommitted != nil || result.GitHub != nil {
		t.Fatalf("git = %+v, github = %+v; want is_repo false and nothing else", result.Git, result.GitHub)
	}
	if result.AbsoluteDir != machine.home || result.RequestID != "request-1" {
		t.Fatalf("absolute_dir = %q, request_id = %q", result.AbsoluteDir, result.RequestID)
	}
}

func TestAMissingDirectoryIsNoRepo(t *testing.T) {
	machine := newMachine(t)

	result := machine.status(filepath.Join(machine.home, "gone"), false)

	if result.Git.IsRepo {
		t.Fatalf("git = %+v; want is_repo false", result.Git)
	}
}

func TestATildeDirectoryIsExpandedToTheHomeDirectory(t *testing.T) {
	machine := newMachine(t)
	directory := machine.repositoryWithoutOrigin()

	result := machine.status("~/projects/solo", false)

	if result.AbsoluteDir != directory || !result.Git.IsRepo {
		t.Fatalf("absolute_dir = %q, is_repo = %v; want %q and a repository", result.AbsoluteDir, result.Git.IsRepo, directory)
	}
}

func TestARequestWithoutAnAbsoluteDirectoryIsRefused(t *testing.T) {
	for _, directory := range []string{"", "projects/demo"} {
		machine := newMachine(t)

		result := machine.collector().Answer(context.Background(), wire.RepoStatus{RequestID: "request-1", Dir: directory})

		if result.OK || result.Error == "" || result.Git != nil || result.RequestID != "request-1" {
			t.Errorf("dir %q: result = %+v; want a refusal that names its reason", directory, result)
		}
	}
}

func TestARepositoryWithoutOriginHasNoRemoteAndNoDefaultBranch(t *testing.T) {
	machine := newMachine(t)
	directory := machine.repositoryWithoutOrigin()
	head := machine.git(directory, "rev-parse", "--short", "HEAD")

	git := machine.status(directory, true).Git

	if value(git.Branch) != "main" || value(git.Head) != head {
		t.Fatalf("branch = %s, head = %s; want main, %s", value(git.Branch), value(git.Head), head)
	}
	if git.RemoteURL != nil || git.GitHubRepo != nil || git.DefaultBranch != nil || git.VsDefault != nil {
		t.Fatalf("git = %+v; want no remote, no GitHub repository, no default branch", git)
	}
}

func TestADetachedHeadHasNoBranchButAHead(t *testing.T) {
	machine := newMachine(t)
	directory := machine.repositoryWithoutOrigin()
	machine.git(directory, "checkout", "-q", "--detach")
	head := machine.git(directory, "rev-parse", "--short", "HEAD")

	git := machine.status(directory, false).Git

	if git.Branch != nil || value(git.Head) != head {
		t.Fatalf("branch = %s, head = %s; want null, %s", value(git.Branch), value(git.Head), head)
	}
}

func TestAnOriginThatIsNotGitHubGetsNoGitHubPart(t *testing.T) {
	machine := newMachine(t)
	directory := machine.clone()
	machine.git(directory, "remote", "set-url", "origin", "https://git.example/example/demo.git")
	calls := machine.gh("exit 0")

	result := machine.status(directory, true)

	if value(result.Git.RemoteURL) != "https://git.example/example/demo.git" || result.Git.GitHubRepo != nil || result.GitHub != nil {
		t.Fatalf("git = %+v, github = %+v; want the remote URL and no GitHub part", result.Git, result.GitHub)
	}
	if _, err := os.Stat(calls); err == nil {
		t.Fatal("gh was run for an origin that is not on github.com")
	}
}

func TestGitHubRemoteURLsInEveryFormNameOwnerAndRepo(t *testing.T) {
	remotes := map[string]string{
		"git@github.com:example/demo.git":             "example/demo",
		"https://github.com/example/demo":             "example/demo",
		"https://user@GitHub.com/example/demo.git/":   "example/demo",
		"http://github.com/example/demo.git":          "example/demo",
		"ssh://git@github.com/example/demo.git":       "example/demo",
		"git://github.com/example/demo.git":           "example/demo",
		"https://github.com/example/demo/extra":       "<null>",
		"https://github.com/example":                  "<null>",
		"git@git.example:example/demo.git":            "<null>",
		"https://github.com.git.example/example/demo": "<null>",
		"/srv/git/example/demo.git":                   "<null>",
	}
	machine := newMachine(t)
	directory := machine.clone()
	for remote, want := range remotes {
		machine.git(directory, "remote", "set-url", "origin", remote)

		git := machine.status(directory, false).Git

		if value(git.GitHubRepo) != want {
			t.Errorf("origin %s: github_repo = %s, want %s", remote, value(git.GitHubRepo), want)
		}
	}
}

func TestCommitsAheadOfAndBehindTheDefaultBranchAreCounted(t *testing.T) {
	machine := newMachine(t)
	directory := machine.clone()
	upstream := filepath.Join(machine.home, "projects", "solo")
	machine.commit(upstream, "upstream.txt", "a\nb\n", "Upstream moves on")
	machine.git(directory, "fetch", "-q", "origin")
	machine.git(directory, "checkout", "-q", "-b", "feature")
	machine.commit(directory, "first.txt", "1\n2\n3\n", "First")
	machine.commit(directory, "README.md", "two\n", "Second")

	git := machine.status(directory, false).Git

	if value(git.Branch) != "feature" || value(git.DefaultBranch) != "main" {
		t.Fatalf("branch = %s, default_branch = %s; want feature, main", value(git.Branch), value(git.DefaultBranch))
	}
	want := wire.RepoVsDefault{Files: 2, Additions: 4, Deletions: 1, Ahead: 2, Behind: 1}
	if git.VsDefault == nil || *git.VsDefault != want {
		t.Fatalf("vs_default = %+v, want %+v", git.VsDefault, want)
	}
}

func TestUncommittedChangesAndUntrackedFilesAreCounted(t *testing.T) {
	machine := newMachine(t)
	directory := machine.clone()
	machine.write(filepath.Join(directory, "README.md"), "changed\nand longer\n")
	machine.write(filepath.Join(directory, "staged.txt"), "staged\n")
	machine.git(directory, "add", "staged.txt")
	machine.write(filepath.Join(directory, "new-one.txt"), "x\n")
	machine.write(filepath.Join(directory, "new-two.txt"), "y\n")

	git := machine.status(directory, false).Git

	want := wire.RepoUncommitted{Files: 2, Additions: 3, Deletions: 1, Untracked: 2}
	if git.Uncommitted == nil || *git.Uncommitted != want {
		t.Fatalf("uncommitted = %+v, want %+v", git.Uncommitted, want)
	}
}

func TestCollectingLeavesAStaleIndexUnrefreshed(t *testing.T) {
	machine := newMachine(t)
	directory := machine.clone()
	touched := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(directory, "README.md"), touched, touched); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(directory, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}

	machine.status(directory, false)

	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the index was rewritten while the status was collected")
	}
}

func TestAGitThatHangsIsCutOffAndReadsAsNoRepo(t *testing.T) {
	machine := newMachine(t)
	directory := machine.repositoryWithoutOrigin()
	machine.tool("git", "sleep 30\n")

	result := machine.quickCollector().Answer(context.Background(), wire.RepoStatus{RequestID: "request-1", Dir: directory})

	if !result.OK || result.Git == nil || result.Git.IsRepo {
		t.Fatalf("result = %+v; want a collected status that is no repository", result)
	}
}
