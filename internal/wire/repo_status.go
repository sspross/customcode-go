package wire

type RepoStatus struct {
	RequestID     string `json:"request_id"`
	Dir           string `json:"dir"`
	IncludeGitHub bool   `json:"include_github"`
}

func (RepoStatus) Type() string { return "repo_status" }

func init() { register[RepoStatus]() }
