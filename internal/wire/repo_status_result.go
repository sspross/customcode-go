package wire

const (
	RepoGitHubOK              = "ok"
	RepoGitHubError           = "error"
	RepoGitHubMissing         = "gh_missing"
	RepoGitHubUnauthenticated = "gh_unauthenticated"

	RepoChecksFail    = "fail"
	RepoChecksPending = "pending"
	RepoChecksPass    = "pass"
)

type RepoStatusResult struct {
	RequestID   string      `json:"request_id"`
	OK          bool        `json:"ok"`
	AbsoluteDir string      `json:"absolute_dir,omitempty"`
	Git         *RepoGit    `json:"git,omitempty"`
	GitHub      *RepoGitHub `json:"github,omitempty"`
	Error       string      `json:"error,omitempty"`
}

type RepoGit struct {
	IsRepo        bool             `json:"is_repo"`
	Branch        *string          `json:"branch"`
	Head          *string          `json:"head"`
	Uncommitted   *RepoUncommitted `json:"uncommitted"`
	DefaultBranch *string          `json:"default_branch"`
	VsDefault     *RepoVsDefault   `json:"vs_default"`
	RemoteURL     *string          `json:"remote_url"`
	GitHubRepo    *string          `json:"github_repo"`
}

type RepoUncommitted struct {
	Files     int `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Untracked int `json:"untracked"`
}

type RepoVsDefault struct {
	Files     int `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Ahead     int `json:"ahead"`
	Behind    int `json:"behind"`
}

type RepoGitHub struct {
	State      string           `json:"state"`
	Error      string           `json:"error"`
	RepoURL    string           `json:"repo_url"`
	PR         *RepoPullRequest `json:"pr"`
	OpenPRs    *int             `json:"open_prs"`
	OpenIssues *int             `json:"open_issues"`
}

type RepoPullRequest struct {
	Number int     `json:"number"`
	Title  string  `json:"title"`
	State  string  `json:"state"`
	URL    string  `json:"url"`
	Checks *string `json:"checks"`
}

func (RepoStatusResult) Type() string { return "repo_status_result" }

func init() { register[RepoStatusResult]() }
