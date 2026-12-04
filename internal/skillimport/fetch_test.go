package skillimport_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/skillimport"
	"github.com/sspross/customcode-go/internal/skillimport/skilltest"
)

func assertRefused(t *testing.T, err error, status int, sentence string) {
	t.Helper()
	var refused *configstore.Refused
	if !errors.As(err, &refused) {
		t.Fatalf("error = %v, want a refusal with status %d", err, status)
	}
	if refused.Status != status || refused.Sentence != sentence {
		t.Fatalf("refusal:\n got  %d %q\n want %d %q", refused.Status, refused.Sentence, status, sentence)
	}
}

func fetched(t *testing.T, members []skilltest.Member) skillimport.Archive {
	t.Helper()
	upstream := skilltest.NewUpstream()
	upstream.Publish(skilltest.OwnerRepo, "main", skilltest.TarballOf(members))
	archive, err := skillimport.NewFetcher(upstream.Client()).Fetch(context.Background(), skilltest.OwnerRepo, "main")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	return archive
}

func fetchedFiles(t *testing.T, files map[string]string) skillimport.Archive {
	t.Helper()
	return fetched(t, skilltest.FileMembers(skilltest.Root, files))
}

func TestOwnerRepoParsing(t *testing.T) {
	for given, want := range map[string]string{
		"octo/skills":           "octo/skills",
		"  octo/skills \n":      "octo/skills",
		"Octo-1/sk.ills_x":      "Octo-1/sk.ills_x",
		"a/" + repeat("b", 100): "a/" + repeat("b", 100),
	} {
		got, err := skillimport.ParseOwnerRepo(given)
		if err != nil || got != want {
			t.Errorf("ParseOwnerRepo(%q) = %q, %v; want %q", given, got, err, want)
		}
	}
	for _, given := range []string{
		"", "octo", "octo/", "/skills", "octo/skills/extra", "https://github.com/octo/skills",
		"octo skills/x", "-octo/skills", "octo/.skills", "a/" + repeat("b", 101), "octo/skills?x=1", "octo/..",
	} {
		_, err := skillimport.ParseOwnerRepo(given)
		assertRefused(t, err, http.StatusUnprocessableEntity,
			"'"+given+"' is not an owner/repo. Give a GitHub repository as 'owner/repo' (a URL is not accepted).")
	}
}

func repeat(text string, count int) string {
	return strings.Repeat(text, count)
}

func TestRefParsing(t *testing.T) {
	for given, want := range map[string]string{
		"":             "HEAD",
		"   ":          "HEAD",
		"main":         "main",
		" v1.2.3 ":     "v1.2.3",
		"feature/x-1":  "feature/x-1",
		"9f1c2ab":      "9f1c2ab",
		"release/2026": "release/2026",
	} {
		got, err := skillimport.ParseRef(given)
		if err != nil || got != want {
			t.Errorf("ParseRef(%q) = %q, %v; want %q", given, got, err, want)
		}
	}
	for _, given := range []string{"../main", "feature//x", "/main", "main/", "a b", "main?x", "-flag", "a/../b"} {
		_, err := skillimport.ParseRef(given)
		assertRefused(t, err, http.StatusUnprocessableEntity,
			"'"+given+"' is not a usable git ref. Use a branch, tag or commit.")
	}
}

func TestOneRequestAsksCodeloadForTheArchiveThatNamesItsCommit(t *testing.T) {
	upstream := skilltest.NewUpstream()
	upstream.PublishFiles("feature/x", skilltest.RepoFiles())

	archive, err := skillimport.NewFetcher(upstream.Client()).Fetch(context.Background(), skilltest.OwnerRepo, "feature/x")
	if err != nil {
		t.Fatal(err)
	}

	want := []skilltest.Request{{
		Path:      "/octo/skills/legacy.tar.gz/feature/x",
		UserAgent: "customcode-skill-import",
		Accept:    "application/x-gzip",
	}}
	if got := upstream.Requests(); !reflect.DeepEqual(got, want) {
		t.Fatalf("requests = %+v, want %+v", got, want)
	}
	if archive.OwnerRepo != skilltest.OwnerRepo || archive.Ref != "feature/x" || archive.ResolvedSHA != skilltest.SHA {
		t.Fatalf("archive = %s at %s, commit %q", archive.OwnerRepo, archive.Ref, archive.ResolvedSHA)
	}
	if !reflect.DeepEqual(archive.Files, skilltest.RepoFiles()) {
		t.Fatalf("files = %v", archive.Files)
	}
	if skillimport.ArchiveURL(skilltest.OwnerRepo, "feature/x") != "https://codeload.github.com/octo/skills/legacy.tar.gz/feature/x" {
		t.Fatalf("archive URL = %s", skillimport.ArchiveURL(skilltest.OwnerRepo, "feature/x"))
	}
}

func TestUpstreamFailuresAreBadGateways(t *testing.T) {
	answering := func(status int) *skillimport.Fetcher {
		return skillimport.NewFetcher(skilltest.ClientReaching(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(status)
		})))
	}
	_, err := answering(http.StatusNotFound).Fetch(context.Background(), "octo/gone", "main")
	assertRefused(t, err, http.StatusBadGateway, "GitHub has no public repository 'octo/gone', or no ref 'main'.")

	_, err = answering(http.StatusServiceUnavailable).Fetch(context.Background(), "octo/skills", "main")
	assertRefused(t, err, http.StatusBadGateway, "GitHub answered 503 for 'octo/skills' at 'main'.")

	_, err = answering(http.StatusFound).Fetch(context.Background(), "octo/skills", "main")
	assertRefused(t, err, http.StatusBadGateway, "GitHub answered 302 for 'octo/skills' at 'main'.")
}

func TestAGateThatDoesNotListGitHubIsABadGateway(t *testing.T) {
	fetcher := skillimport.NewFetcher(skilltest.ClientBehindAGateThatDeniesGitHub())
	_, err := fetcher.Fetch(context.Background(), "octo/skills", "main")
	var refused *configstore.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusBadGateway {
		t.Fatalf("error = %v, want a 502", err)
	}
	if !strings.HasPrefix(refused.Sentence, "Could not reach GitHub to fetch 'octo/skills': ") ||
		!strings.Contains(refused.Sentence, "not on the outbound list") {
		t.Fatalf("sentence = %q", refused.Sentence)
	}
}

func TestAnArchiveLargerThanTheDownloadLimitIsRefused(t *testing.T) {
	upstream := skilltest.NewUpstream()
	archive := skilltest.Tarball(skilltest.RepoFiles())
	upstream.Publish(skilltest.OwnerRepo, "main", archive)
	exact := int64(len(archive))

	if _, err := skillimport.NewFetcher(upstream.Client()).WithLimits(exact, 1<<20).Fetch(context.Background(), skilltest.OwnerRepo, "main"); err != nil {
		t.Fatalf("an archive exactly on the limit: %v", err)
	}
	_, err := skillimport.NewFetcher(upstream.Client()).WithLimits(exact-1, 1<<20).Fetch(context.Background(), skilltest.OwnerRepo, "main")
	assertRefused(t, err, http.StatusBadGateway, "'octo/skills' is larger than this importer will download.")
}

func TestAnArchiveThatExpandsPastTheReadLimitIsRefused(t *testing.T) {
	upstream := skilltest.NewUpstream()
	upstream.PublishFiles("main", map[string]string{"a.md": repeat("a", 600), "b.md": repeat("b", 400)})
	fetcher := skillimport.NewFetcher(upstream.Client())

	if _, err := fetcher.WithLimits(1<<20, 1000).Fetch(context.Background(), skilltest.OwnerRepo, "main"); err != nil {
		t.Fatalf("an archive exactly on the limit: %v", err)
	}
	_, err := fetcher.WithLimits(1<<20, 999).Fetch(context.Background(), skilltest.OwnerRepo, "main")
	assertRefused(t, err, http.StatusBadGateway, "'octo/skills' expands to more than this importer will read.")
}

func TestBytesThatAreNoArchiveAreABadGateway(t *testing.T) {
	upstream := skilltest.NewUpstream()
	upstream.Publish(skilltest.OwnerRepo, "main", []byte("<html>rate limited</html>"))
	_, err := skillimport.NewFetcher(upstream.Client()).Fetch(context.Background(), skilltest.OwnerRepo, "main")
	var refused *configstore.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusBadGateway ||
		!strings.HasPrefix(refused.Sentence, "GitHub did not send a readable archive for 'octo/skills': ") {
		t.Fatalf("error = %v", err)
	}
}

func TestExtractionKeepsRegularTextFilesBelowTheRootDirectory(t *testing.T) {
	members := skilltest.FileMembers(skilltest.Root, map[string]string{
		"skills/tdd/SKILL.md":            "tdd",
		"skills/tdd/__pycache__/x.md":    "litter",
		"skills/tdd/.credentials.json":   "secret",
		"skills/tdd/state.sqlite":        "db",
		"skills/tdd/logo.png":            "\x89PNG\xff\xfe",
		"skills/tdd/latin1.md":           "caf\xe9",
		"skills/tdd/sessions/kept.md":    "below a skill, 'sessions' is an ordinary directory",
		"skills/tdd/" + repeat("n", 500): "too long",
	})
	members = append(members,
		skilltest.Member{Name: skilltest.Root + "/skills/tdd/link.md", Typeflag: '2', Linkname: "SKILL.md"},
		skilltest.Member{Name: "elsewhere/skills/tdd/outside.md", Content: "outside", Typeflag: '0'},
		skilltest.Member{Name: skilltest.Root + "/skills/tdd/../escape.md", Content: "escape", Typeflag: '0'},
		skilltest.Member{Name: skilltest.Root + "/skills/tdd/back\\slash.md", Content: "backslash", Typeflag: '0'},
	)

	archive := fetched(t, members)

	want := map[string]string{
		"skills/tdd/SKILL.md":         "tdd",
		"skills/tdd/sessions/kept.md": "below a skill, 'sessions' is an ordinary directory",
	}
	if !reflect.DeepEqual(archive.Files, want) {
		t.Fatalf("files = %v, want %v", archive.Files, want)
	}
}

func TestTheResolvedCommitComesFromTheRootDirectoryName(t *testing.T) {
	for root, want := range map[string]string{
		"octo-skills-9f1c2ab":            "9f1c2ab",
		"octo-skills-" + repeat("a", 40): repeat("a", 40),
		"Octo-Skills-0123abc":            "0123abc",
		"octo-skills-main":               "",
		"octo-skills-9F1C2AB":            "",
		"octo-skills-9f1c2":              "",
		"octo-skills-" + repeat("a", 41): "",
		"skills":                         "",
	} {
		archive := fetched(t, skilltest.FileMembers(root, map[string]string{"SKILL.md": "x"}))
		if archive.ResolvedSHA != want {
			t.Errorf("root %s: resolved commit = %q, want %q", root, archive.ResolvedSHA, want)
		}
		if archive.Files["SKILL.md"] != "x" {
			t.Errorf("root %s: files = %v", root, archive.Files)
		}
	}
}
