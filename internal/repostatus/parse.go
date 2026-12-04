package repostatus

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	githubHost       = "github.com"
	gitSuffix        = ".git"
	scpLikePrefix    = "git@"
	untrackedPrefix  = "??"
	numstatFields    = 3
	ownerAndRepo     = 2
	leftAndRight     = 2
	remoteNamePrefix = "origin/"
)

var remoteURLSchemes = []string{"https://", "http://", "ssh://", "git://"}

type numstat struct {
	files, additions, deletions int
}

func sumNumstat(output string) numstat {
	var sum numstat
	for line := range strings.Lines(output) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) < numstatFields || fields[2] == "" {
			continue
		}
		sum.files++
		sum.additions += countOf(fields[0])
		sum.deletions += countOf(fields[1])
	}
	return sum
}

func countOf(token string) int {
	count, ok := digits(strings.TrimSpace(token))
	if !ok {
		return 0
	}
	return count
}

func digits(token string) (int, bool) {
	if token == "" || strings.Trim(token, "0123456789") != "" {
		return 0, false
	}
	count, err := strconv.Atoi(token)
	return count, err == nil
}

func countUntracked(porcelain string) int {
	untracked := 0
	for line := range strings.Lines(porcelain) {
		if strings.HasPrefix(line, untrackedPrefix) {
			untracked++
		}
	}
	return untracked
}

func parseBehindAndAhead(output string) (behind, ahead int) {
	parts := strings.Fields(output)
	if len(parts) != leftAndRight {
		return 0, 0
	}
	behind, behindOK := digits(parts[0])
	ahead, aheadOK := digits(parts[1])
	if !behindOK || !aheadOK {
		return 0, 0
	}
	return behind, ahead
}

func parseGitHubRepo(remoteURL string) (string, bool) {
	hostAndPath, ok := hostAndPathOf(strings.TrimSpace(remoteURL))
	if !ok {
		return "", false
	}
	host, path, hasPath := strings.Cut(hostAndPath, "/")
	if !hasPath || !strings.EqualFold(host, githubHost) {
		return "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), gitSuffix)
	parts := strings.Split(path, "/")
	if len(parts) != ownerAndRepo || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	return parts[0] + "/" + parts[1], true
}

func hostAndPathOf(url string) (string, bool) {
	if scpLike, isSCPLike := strings.CutPrefix(url, scpLikePrefix); isSCPLike {
		host, path, hasPath := strings.Cut(scpLike, ":")
		if !hasPath {
			return "", false
		}
		return host + "/" + path, true
	}
	for _, scheme := range remoteURLSchemes {
		afterScheme, hasScheme := strings.CutPrefix(url, scheme)
		if !hasScheme {
			continue
		}
		authority, path, _ := strings.Cut(afterScheme, "/")
		if _, host, hasUserInfo := strings.Cut(authority, "@"); hasUserInfo {
			authority = host
		}
		return authority + "/" + path, true
	}
	return "", false
}

var (
	failingCheckStates = []string{"FAILURE", "ERROR", "CANCELLED", "TIMED_OUT"}
	pendingCheckStates = []string{"PENDING", "QUEUED", "IN_PROGRESS", "EXPECTED"}
	passingCheckStates = []string{"SUCCESS", "SKIPPED", "NEUTRAL"}
	checkStateFields   = []string{"conclusion", "status", "state"}
)

func rollUpChecks(rollup []json.RawMessage) *string {
	sawFail, sawPending, sawPass := false, false, false
	for _, item := range rollup {
		tokens := checkTokens(item)
		switch {
		case anyOf(tokens, failingCheckStates):
			sawFail = true
		case anyOf(tokens, pendingCheckStates):
			sawPending = true
		case anyOf(tokens, passingCheckStates):
			sawPass = true
		}
	}
	switch {
	case sawFail:
		return new(wire.RepoChecksFail)
	case sawPending:
		return new(wire.RepoChecksPending)
	case sawPass:
		return new(wire.RepoChecksPass)
	}
	return nil
}

func checkTokens(item json.RawMessage) map[string]bool {
	var fields map[string]any
	if json.Unmarshal(item, &fields) != nil {
		return nil
	}
	tokens := map[string]bool{}
	for _, name := range checkStateFields {
		if value, isText := fields[name].(string); isText && value != "" {
			tokens[strings.ToUpper(value)] = true
		}
	}
	return tokens
}

func anyOf(tokens map[string]bool, states []string) bool {
	for _, state := range states {
		if tokens[state] {
			return true
		}
	}
	return false
}

type pullRequestView struct {
	Number            int             `json:"number"`
	Title             string          `json:"title"`
	State             string          `json:"state"`
	URL               string          `json:"url"`
	StatusCheckRollup json.RawMessage `json:"statusCheckRollup"`
}

func parsePullRequest(printed string) *wire.RepoPullRequest {
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(printed), &fields) != nil || len(fields) == 0 {
		return nil
	}
	var view pullRequestView
	if json.Unmarshal([]byte(printed), &view) != nil {
		return nil
	}
	pullRequest := &wire.RepoPullRequest{Number: view.Number, Title: view.Title, State: view.State, URL: view.URL}
	var rollup []json.RawMessage
	if json.Unmarshal(view.StatusCheckRollup, &rollup) == nil {
		pullRequest.Checks = rollUpChecks(rollup)
	}
	return pullRequest
}

func parseTotalCount(printed string) *int {
	var found struct {
		TotalCount *int `json:"total_count"`
	}
	if json.Unmarshal([]byte(printed), &found) != nil {
		return nil
	}
	return found.TotalCount
}
