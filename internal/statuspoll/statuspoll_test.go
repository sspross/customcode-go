package statuspoll_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/statuspoll"
	"github.com/sspross/customcode-go/internal/version"
)

const (
	statusPath  = "/api/status"
	emptyStatus = `{"terminals":{},"projects":[],"project_agent_states":{},"terminal_agent_states":{},"version":"1.4.0-rc.1","machines":{},` +
		`"drops":{},"repos":{},"parcels":{},"tunnels":{},"os_updates":{},"outpost_upgrade_failures":{}}` + "\n"
)

func releasedAs(t *testing.T, release string) {
	t.Helper()
	before := version.Version
	version.Version = release
	t.Cleanup(func() { version.Version = before })
}

func pollOf(target string, sources ...statuspoll.Source) apitest.Answer {
	recorder := httptest.NewRecorder()
	statuspoll.NewHandler(httpserver.Dependencies{URL: apitest.ServerURL}, sources...).
		ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, http.NoBody))
	return apitest.Answer{Status: recorder.Code, Header: recorder.Header(), Body: recorder.Body.String()}
}

func contributing(contributor statuspoll.Contributor) statuspoll.Source {
	return func(httpserver.Dependencies) statuspoll.Contributor { return contributor }
}

func TestAnEmptyWorkspaceAnswersEveryKeyEmptyAndTheReleaseVersion(t *testing.T) {
	releasedAs(t, "1.4.0-rc.1")
	server := apitest.NewServer(t)

	answer := server.Get(statusPath, server.LogIn(t)...)

	if answer.Status != 200 || answer.Body != emptyStatus {
		t.Fatalf("status = %d, body = %s; want 200 and %s", answer.Status, answer.Body, emptyStatus)
	}
	if contentType := answer.Header.Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", contentType)
	}
	apitest.AssertFitsDocument(t, "GET", statusPath, answer)
}

func TestWithoutASessionThePollIs401(t *testing.T) {
	server := apitest.NewServer(t)

	answer := server.Get(statusPath)

	want := `{"detail":"Unauthorized"}` + "\n"
	if answer.Status != 401 || answer.Body != want {
		t.Fatalf("status = %d, body = %s; want 401 and %s", answer.Status, answer.Body, want)
	}
}

func TestEveryRegisteredContributorFillsItsOwnPartOfOneAnswer(t *testing.T) {
	releasedAs(t, "1.4.0-rc.1")
	presence := contributing(func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
		status.Projects = append(status.Projects, 4, 9)
		return nil
	})
	tunnels := contributing(func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
		status.Tunnels["3"] = api.EditorTunnelOut{Enabled: true, Name: "vm"}
		return nil
	})

	answer := pollOf(statusPath, presence, tunnels)

	want := `{"terminals":{},"projects":[4,9],"project_agent_states":{},"terminal_agent_states":{},"version":"1.4.0-rc.1","machines":{},` +
		`"drops":{},"repos":{},"parcels":{},"tunnels":{"3":{"enabled":true,"name":"vm","report":null}},"os_updates":{},"outpost_upgrade_failures":{}}` + "\n"
	if answer.Status != 200 || answer.Body != want {
		t.Fatalf("status = %d, body = %s; want 200 and %s", answer.Status, answer.Body, want)
	}
	apitest.AssertFitsDocument(t, "GET", statusPath, answer)
}

func TestAContributorIsBuiltOnceFromTheDependenciesAndNotPerPoll(t *testing.T) {
	built := 0
	var seenURL string
	source := func(dependencies httpserver.Dependencies) statuspoll.Contributor {
		built++
		seenURL = dependencies.URL
		return func(context.Context, statuspoll.Query, *api.StatusOut) error { return nil }
	}
	handler := statuspoll.NewHandler(httpserver.Dependencies{URL: apitest.ServerURL}, source)

	for range 3 {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, statusPath, http.NoBody))
	}

	if built != 1 || seenURL != apitest.ServerURL {
		t.Fatalf("built %d times with URL %q; want once with %q", built, seenURL, apitest.ServerURL)
	}
}

func TestAContributorReceivesTheProjectWhoseRepoStatusIsLookedAt(t *testing.T) {
	cases := []struct {
		target string
		want   int
		given  bool
	}{
		{statusPath, 0, false},
		{statusPath + "?repo_project=12", 12, true},
	}
	for _, testCase := range cases {
		var seen statuspoll.Query
		answer := pollOf(testCase.target, contributing(func(_ context.Context, query statuspoll.Query, _ *api.StatusOut) error {
			seen = query
			return nil
		}))

		if answer.Status != 200 || seen.HasRepoProject != testCase.given || seen.RepoProjectID != testCase.want {
			t.Errorf("%s: status = %d, query = %+v; want 200, given %v and project %d",
				testCase.target, answer.Status, seen, testCase.given, testCase.want)
		}
	}
}

func TestARepoProjectThatIsNoIntegerIs422AndReachesNoContributor(t *testing.T) {
	for _, target := range []string{statusPath + "?repo_project=vm", statusPath + "?repo_project="} {
		calls := 0
		answer := pollOf(target, contributing(func(context.Context, statuspoll.Query, *api.StatusOut) error {
			calls++
			return nil
		}))

		want := `{"detail":[{"type":"int_parsing","loc":["query","repo_project"],` +
			`"msg":"Input should be a valid integer, unable to parse string as an integer"}]}` + "\n"
		if answer.Status != 422 || answer.Body != want || calls != 0 {
			t.Errorf("%s: status = %d, body = %s, contributor calls = %d; want 422, %s and 0",
				target, answer.Status, answer.Body, calls, want)
		}
	}
}

func TestAContributorThatLeavesAMapOrListNilStillAnswersItEmpty(t *testing.T) {
	releasedAs(t, "1.4.0-rc.1")

	answer := pollOf(statusPath, contributing(func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
		status.Machines = nil
		status.Projects = nil
		return nil
	}))

	if answer.Status != 200 || answer.Body != emptyStatus {
		t.Fatalf("status = %d, body = %s; want 200 and %s", answer.Status, answer.Body, emptyStatus)
	}
}

func TestAFailingContributorFailsThePollWithoutAPartialAnswer(t *testing.T) {
	answer := pollOf(statusPath,
		contributing(func(_ context.Context, _ statuspoll.Query, status *api.StatusOut) error {
			status.Projects = append(status.Projects, 4)
			return nil
		}),
		contributing(func(context.Context, statuspoll.Query, *api.StatusOut) error {
			return errors.New("the hub is gone")
		}))

	want := `{"detail":"Internal Server Error"}` + "\n"
	if answer.Status != 500 || answer.Body != want {
		t.Fatalf("status = %d, body = %s; want 500 and %s", answer.Status, answer.Body, want)
	}
}
