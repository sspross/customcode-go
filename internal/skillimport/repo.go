package skillimport

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/sspross/customcode-go/internal/configstore"
)

const DefaultTrackedRef = "HEAD"

var repoPartPattern = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9._-]{0,99}\z`)

func refuse(status int, format string, args ...any) error {
	return &configstore.Refused{Status: status, Sentence: fmt.Sprintf(format, args...)}
}

func ParseOwnerRepo(text string) (string, error) {
	owner, repo, hasSlash := strings.Cut(strings.TrimSpace(text), "/")
	if !hasSlash || !repoPartPattern.MatchString(owner) || !repoPartPattern.MatchString(repo) {
		return "", refuse(http.StatusUnprocessableEntity,
			"'%s' is not an owner/repo. Give a GitHub repository as 'owner/repo' (a URL is not accepted).", text)
	}
	return owner + "/" + repo, nil
}

func ParseRef(text string) (string, error) {
	candidate := strings.TrimSpace(text)
	if candidate == "" {
		return DefaultTrackedRef, nil
	}
	for segment := range strings.SplitSeq(candidate, "/") {
		if !repoPartPattern.MatchString(segment) {
			return "", refuse(http.StatusUnprocessableEntity,
				"'%s' is not a usable git ref. Use a branch, tag or commit.", text)
		}
	}
	return candidate, nil
}
