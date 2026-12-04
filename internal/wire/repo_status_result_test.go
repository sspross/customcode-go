package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestRepoStatusResultGolden(t *testing.T) {
	assertGolden(t, wire.RepoStatusResult{
		RequestID:   "3f2a9c",
		OK:          true,
		AbsoluteDir: "/home/user/projects/demo",
		Git: &wire.RepoGit{
			IsRepo:        true,
			Branch:        new("feature"),
			Head:          new("1a2b3c4"),
			Uncommitted:   &wire.RepoUncommitted{Files: 2, Additions: 10, Deletions: 3, Untracked: 1},
			DefaultBranch: new("main"),
			VsDefault:     &wire.RepoVsDefault{Files: 4, Additions: 20, Deletions: 5, Ahead: 2, Behind: 1},
			RemoteURL:     new("https://github.com/example/demo.git"),
			GitHubRepo:    new("example/demo"),
		},
		GitHub: &wire.RepoGitHub{
			State:      wire.RepoGitHubOK,
			RepoURL:    "https://github.com/example/demo",
			PR:         &wire.RepoPullRequest{Number: 7, Title: "Add the feature", State: "OPEN", URL: "https://github.com/example/demo/pull/7", Checks: new(wire.RepoChecksPass)},
			OpenPRs:    new(3),
			OpenIssues: new(12),
		},
	})
}

func TestARefusedRepoStatusCarriesOnlyItsError(t *testing.T) {
	encoded, err := wire.Encode(wire.RepoStatusResult{RequestID: "3f2a9c", Error: "dir is not an absolute path"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"repo_status_result","request_id":"3f2a9c","ok":false,"error":"dir is not an absolute path"}`
	if string(encoded) != want {
		t.Fatalf("encoded = %s\nwant      %s", encoded, want)
	}
}

func TestADirectoryThatIsNoRepositoryCarriesNullFields(t *testing.T) {
	encoded, err := wire.Encode(wire.RepoStatusResult{RequestID: "3f2a9c", OK: true, AbsoluteDir: "/home/user/notes", Git: &wire.RepoGit{}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"repo_status_result","request_id":"3f2a9c","ok":true,"absolute_dir":"/home/user/notes","git":{"is_repo":false,"branch":null,"head":null,"uncommitted":null,"default_branch":null,"vs_default":null,"remote_url":null,"github_repo":null}}`
	if string(encoded) != want {
		t.Fatalf("encoded = %s\nwant      %s", encoded, want)
	}
}
