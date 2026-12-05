package rucksack_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/skillimport/skilltest"
)

const (
	skillSourcesPath = "/api/rucksack/skill-sources"
	offeredPath      = skillSourcesPath + "/offered"
	sourcePath       = skillSourcesPath + "/{source_id}"
	updatePath       = sourcePath + "/update"
)

type importer struct {
	client
	upstream *skilltest.Upstream
	changes  *int
}

func loggedInWithClient(t *testing.T, outbound *http.Client) client {
	t.Helper()
	server := apitest.NewServerWithOutbound(t, outbound)
	return client{t: t, server: server, cookies: server.LogIn(t)}
}

func importing(t *testing.T) importer {
	t.Helper()
	upstream := skilltest.NewUpstream()
	upstream.PublishFiles("HEAD", skilltest.RepoFiles())
	rucksack := loggedInWithClient(t, upstream.Client())
	changes := 0
	rucksack.server.Config.OnChange(func(context.Context) { changes++ })
	return importer{client: rucksack, upstream: upstream, changes: &changes}
}

func importBody(t *testing.T, ownerRepo, ref string, names ...string) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"owner_repo": ownerRepo, "ref": ref, "skill_names": names})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func namesBody(t *testing.T, names ...string) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"skill_names": names})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func offeredAt(ownerRepo, ref string) string {
	return offeredPath + "?" + url.Values{"owner_repo": {ownerRepo}, "ref": {ref}}.Encode()
}

type skillSource struct {
	ID          int       `json:"id"`
	OwnerRepo   string    `json:"owner_repo"`
	TrackedRef  string    `json:"tracked_ref"`
	ImportedSHA string    `json:"imported_sha"`
	ImportedAt  time.Time `json:"imported_at"`
	Skills      []struct {
		Name      string `json:"name"`
		Directory string `json:"directory"`
		State     string `json:"state"`
	} `json:"skills"`
}

func (s skillSource) picks() []string {
	picks := []string{}
	for _, skill := range s.Skills {
		picks = append(picks, skill.Name+" "+skill.State)
	}
	return picks
}

func (c client) skillSources() []skillSource {
	c.t.Helper()
	sources := []skillSource{}
	for _, raw := range c.listing().SkillSources {
		var source skillSource
		if err := json.Unmarshal(raw, &source); err != nil {
			c.t.Fatal(err)
		}
		sources = append(sources, source)
	}
	return sources
}

func (c client) storedPaths() []string {
	c.t.Helper()
	paths := []string{}
	for _, file := range c.listing().ConfigDir.Files {
		paths = append(paths, file.Section+" "+file.Path)
	}
	return paths
}

func (c client) assertStoredPaths(want ...string) {
	c.t.Helper()
	if got := c.storedPaths(); !slices.Equal(got, want) {
		c.t.Fatalf("stored:\n got  %q\n want %q", got, want)
	}
}

func (c client) textOf(section, path string) string {
	c.t.Helper()
	answer := c.sendFitting(http.StatusOK, "GET", filePath, fileAt(filePath, section, path), "")
	var file struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &file); err != nil {
		c.t.Fatal(err)
	}
	return file.Text
}

func (i importer) imported(names ...string) skillSource {
	i.t.Helper()
	i.sendFitting(http.StatusCreated, "POST", skillSourcesPath, skillSourcesPath, importBody(i.t, skilltest.OwnerRepo, "", names...))
	return i.skillSources()[0]
}

func sourceAt(source skillSource, suffix string) string {
	return skillSourcesPath + "/" + strconv.Itoa(source.ID) + suffix
}

type updateReport struct {
	FilesAdded     int      `json:"files_added"`
	FilesUpdated   int      `json:"files_updated"`
	FilesRemoved   int      `json:"files_removed"`
	SkillsAdded    []string `json:"skills_added"`
	SkillsUnticked []string `json:"skills_unticked"`
	SkillsRemoved  []string `json:"skills_removed"`
	ImportedSHA    string   `json:"imported_sha"`
	Rucksack       struct {
		SkillSources []skillSource `json:"skill_sources"`
	} `json:"rucksack"`
}

func (i importer) updated(source skillSource, names ...string) updateReport {
	i.t.Helper()
	answer := i.sendFitting(http.StatusOK, "POST", updatePath, sourceAt(source, "/update"), namesBody(i.t, names...))
	var report updateReport
	if err := json.Unmarshal([]byte(answer.Body), &report); err != nil {
		i.t.Fatal(err)
	}
	return report
}

func TestTheOfferListsEverySkillTheRepositoryPublishesWithItsAvailability(t *testing.T) {
	rucksack := importing(t)
	rucksack.create("pi", "skills/grilling/SKILL.md", "mine")
	rucksack.withImportedSkill("other/skills", "shared", "skills/research/SKILL.md")

	answer := rucksack.sendFitting(http.StatusOK, "GET", offeredPath, offeredAt(" octo/skills ", ""), "")

	var offer struct {
		OwnerRepo   string `json:"owner_repo"`
		Ref         string `json:"ref"`
		ResolvedSHA string `json:"resolved_sha"`
		Skills      []struct {
			Name      string `json:"name"`
			Path      string `json:"path"`
			Directory string `json:"directory"`
			TakenBy   *struct {
				Kind      string `json:"kind"`
				OwnerRepo string `json:"owner_repo"`
			} `json:"taken_by"`
			NameUsable        bool    `json:"name_usable"`
			UnavailableReason *string `json:"unavailable_reason"`
		} `json:"skills"`
	}
	if err := json.Unmarshal([]byte(answer.Body), &offer); err != nil {
		t.Fatal(err)
	}
	if offer.OwnerRepo != "octo/skills" || offer.Ref != "HEAD" || offer.ResolvedSHA != "9f1c2ab" {
		t.Fatalf("offer = %s at %s, commit %s", offer.OwnerRepo, offer.Ref, offer.ResolvedSHA)
	}
	got := []string{}
	for _, skill := range offer.Skills {
		line := skill.Name + " <- " + skill.Path + " -> " + skill.Directory
		if skill.TakenBy != nil {
			line += " taken by " + skill.TakenBy.Kind + " " + skill.TakenBy.OwnerRepo
		}
		if !skill.NameUsable {
			line += " unusable"
		}
		if (skill.UnavailableReason == nil) != (skill.TakenBy == nil && skill.NameUsable) {
			t.Errorf("%s: reason = %s", skill.Name, text(skill.UnavailableReason))
		}
		got = append(got, line)
	}
	want := []string{
		"Data_Science <- skills/engineering/Data_Science -> skills/Data_Science unusable",
		"grilling <- skills/productivity/deep/grilling -> skills/grilling taken by hand-written ",
		"octo-toolkit <-  -> skills/octo-toolkit",
		"planning <- .agents/skills/planning -> skills/planning",
		"research <- skills/engineering/research -> skills/research taken by source other/skills",
		"reviewing <- skills/.curated/reviewing -> skills/reviewing",
		"shipping <- plugins/release/skills/shipping -> skills/shipping",
		"tdd <- skills/engineering/tdd -> skills/tdd",
		"tdd-course <- skills/engineering/tdd-course -> skills/tdd-course",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("offered:\n got  %q\n want %q", got, want)
	}
	if *rucksack.changes != 1 {
		t.Fatalf("change hook ran %d times; an offer writes nothing", *rucksack.changes)
	}
}

func TestTheOfferForASourceDoesNotCountItsOwnSkillsAsTaken(t *testing.T) {
	rucksack := importing(t)
	source := rucksack.imported("tdd")

	asked := offeredAt("octo/skills", "") + "&for_source_id=" + strconv.Itoa(source.ID)
	if body := rucksack.sendFitting(http.StatusOK, "GET", offeredPath, asked, "").Body; strings.Contains(body, `"kind"`) {
		t.Fatalf("the asking source's own skill counts as taken: %s", body)
	}
	if body := rucksack.sendFitting(http.StatusOK, "GET", offeredPath, offeredAt("octo/skills", ""), "").Body; !strings.Contains(body,
		`"taken_by":{"kind":"source","owner_repo":"octo/skills"}`) {
		t.Fatalf("without an asking source the skill is not taken: %s", body)
	}
}

func TestOfferRefusals(t *testing.T) {
	rucksack := importing(t)
	rucksack.assertInvalidInput("GET", offeredPath, "", "owner_repo")
	rucksack.assertInvalidInput("GET", offeredAt("octo/skills", "")+"&for_source_id=x", "", "for_source_id")
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'https://github.com/octo/skills' is not an owner/repo. Give a GitHub repository as 'owner/repo' (a URL is not accepted).",
		"GET", offeredAt("https://github.com/octo/skills", ""), "")
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'../x' is not a usable git ref. Use a branch, tag or commit.", "GET", offeredAt("octo/skills", "../x"), "")
	rucksack.assertRefused(http.StatusBadGateway,
		"GitHub has no public repository 'octo/skills', or no ref 'v9'.", "GET", offeredAt("octo/skills", "v9"), "")
	if requests := rucksack.upstream.Requests(); len(requests) != 1 {
		t.Fatalf("upstream saw %+v; a refused input asks nothing", requests)
	}
}

func TestAnImportStoresThePickedSkillsReadOnlyInTheSharedSection(t *testing.T) {
	rucksack := importing(t)
	rucksack.upstream.PublishFiles("v1", skilltest.RepoFilesWith(map[string]string{
		"skills/engineering/tdd/logo.md": "\xff\xfe not text",
	}))
	before := time.Now().Add(-time.Second)

	rucksack.sendFitting(http.StatusCreated, "POST", skillSourcesPath, skillSourcesPath,
		importBody(t, "octo/skills", " v1 ", "tdd", "octo-toolkit"))

	listed := rucksack.listing()
	wantFiles := []string{
		"skills/octo-toolkit/.agents/skills/planning/SKILL.md",
		"skills/octo-toolkit/.claude-plugin/plugin.json",
		"skills/octo-toolkit/LICENSE",
		"skills/tdd/SKILL.md",
		"skills/tdd/references/loop.md",
	}
	gotFiles := []string{}
	for _, file := range listed.ConfigDir.Files {
		gotFiles = append(gotFiles, file.Path)
		if file.Section != "shared" || !file.ReadOnly || file.DeployOwned || file.Override.Kind != "refused" {
			t.Errorf("%s: section %s, read-only %t, deploy-owned %t, override %s", file.Path, file.Section, file.ReadOnly, file.DeployOwned, file.Override.Kind)
		}
	}
	for _, want := range wantFiles {
		if !slices.Contains(gotFiles, want) {
			t.Errorf("stored files %q lack %s", gotFiles, want)
		}
	}
	if slices.Contains(gotFiles, "skills/tdd/logo.md") {
		t.Error("a file that is not UTF-8 was stored")
	}
	if got := rucksack.textOf("shared", "skills/tdd/SKILL.md"); got != skilltest.RepoFiles()["skills/engineering/tdd/SKILL.md"] {
		t.Errorf("stored text differs from what upstream published: %q", got)
	}
	for _, harnessKey := range []string{"claude", "pi", "opencode", "codex", "antigravity"} {
		reaches := false
		for _, entry := range listed.ConfigDir.Resolved[harnessKey] {
			reaches = reaches || entry.Path == "skills/tdd/SKILL.md"
		}
		if !reaches {
			t.Errorf("the imported skill does not reach %s", harnessKey)
		}
	}

	sources := rucksack.skillSources()
	if len(sources) != 1 {
		t.Fatalf("sources = %+v", sources)
	}
	source := sources[0]
	if source.OwnerRepo != "octo/skills" || source.TrackedRef != "v1" || source.ImportedSHA != "9f1c2ab" {
		t.Errorf("source = %+v", source)
	}
	if source.ImportedAt.Before(before) || source.ImportedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("imported at %v, want now", source.ImportedAt)
	}
	if want := []string{"octo-toolkit present", "tdd present"}; !slices.Equal(source.picks(), want) {
		t.Errorf("picks = %q, want %q", source.picks(), want)
	}
	if *rucksack.changes != 1 {
		t.Errorf("change hook ran %d times, want once", *rucksack.changes)
	}
}

func TestAnImportedSkillCanBeNeitherWrittenNorShadowed(t *testing.T) {
	rucksack := importing(t)
	rucksack.imported("tdd")
	reason := "skills/tdd was imported from octo/skills. An imported skill belongs to its source and is mirrored " +
		"from upstream on every Update, so it is read-only here. To change one, fork it upstream and import your fork."
	shadowReason := "skills/tdd was imported from octo/skills into the Shared section. No other section may hold a " +
		"file under it: it would override the imported skill for one Harness, and an imported skill is read-only " +
		"with no escape hatch. To change one, fork it upstream and import your fork."
	skillFile := fileAt(filePath, "shared", "skills/tdd/SKILL.md")

	rucksack.assertRefused(http.StatusForbidden, reason, "PUT", skillFile, `{"text":"mine"}`)
	rucksack.assertRefused(http.StatusForbidden, reason, "DELETE", skillFile, "")
	rucksack.assertRefused(http.StatusForbidden, "skills/tdd/SKILL.md cannot be deleted: "+reason,
		"DELETE", fileAt(directoryPath, "shared", "skills/tdd"), "")
	rucksack.assertRefused(http.StatusForbidden, reason, "POST", filePath,
		jsonBody(t, map[string]string{"path": "skills/tdd/extra.md", "section": "shared", "text": "mine"}))
	rucksack.assertRefused(http.StatusForbidden, shadowReason, "POST", filePath,
		jsonBody(t, map[string]string{"path": "skills/tdd/SKILL.md", "section": "claude", "text": "mine"}))
	rucksack.assertRefused(http.StatusForbidden, shadowReason, "POST", overridePath,
		jsonBody(t, map[string]string{"path": "skills/tdd", "section": "pi", "unit": "skill"}))
	rucksack.assertStoredPaths("shared skills/tdd/SKILL.md", "shared skills/tdd/references/loop.md")
}

func TestAnImportThatCollidesIsRefusedWholeAndStoresNothing(t *testing.T) {
	rucksack := importing(t)
	rucksack.create("codex", "skills/research/mine.md", "mine")
	rucksack.create("shared", "skills/tdd/SKILL.md", "mine")
	rucksack.withImportedSkill("other/skills", "shared", "skills/grilling/SKILL.md")

	rucksack.assertRefused(http.StatusConflict,
		"These files already exist and are not this import's to replace: skills/grilling/SKILL.md, skills/research/mine.md, skills/tdd/SKILL.md",
		"POST", skillSourcesPath, importBody(t, "octo/skills", "", "grilling", "planning", "research", "tdd"))

	rucksack.assertStoredPaths("shared skills/grilling/SKILL.md", "codex skills/research/mine.md", "shared skills/tdd/SKILL.md")
	if sources := rucksack.skillSources(); len(sources) != 1 || sources[0].OwnerRepo != "other/skills" {
		t.Fatalf("sources = %+v, want only the earlier one", sources)
	}
	if *rucksack.changes != 2 {
		t.Fatalf("change hook ran %d times; a refused import changes nothing", *rucksack.changes)
	}
}

func TestImportRefusals(t *testing.T) {
	rucksack := importing(t)
	rucksack.upstream.PublishFiles("twins", map[string]string{"skills/a/twin/SKILL.md": "x", "skills/b/twin/SKILL.md": "x"})

	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"skill_names":["tdd"]}`, "owner_repo")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"","skill_names":["tdd"]}`, "owner_repo")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"`+strings.Repeat("a", 201)+`","skill_names":["tdd"]}`, "owner_repo")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"octo/skills","ref":7,"skill_names":["tdd"]}`, "ref")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"octo/skills"}`, "skill_names")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"octo/skills","skill_names":[]}`, "skill_names")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"octo/skills","skill_names":"tdd"}`, "skill_names")
	rucksack.assertInvalidInput("POST", skillSourcesPath, `{"owner_repo":"octo/skills","skill_names":[1]}`, "skill_names")
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'octo' is not an owner/repo. Give a GitHub repository as 'owner/repo' (a URL is not accepted).",
		"POST", skillSourcesPath, importBody(t, "octo", "", "tdd"))
	if requests := rucksack.upstream.Requests(); len(requests) != 0 {
		t.Fatalf("upstream saw %+v; a refused input asks nothing", requests)
	}

	rucksack.assertRefused(http.StatusUnprocessableEntity, "octo/skills does not offer a skill named 'internal-audit'.",
		"POST", skillSourcesPath, importBody(t, "octo/skills", "", "tdd", "internal-audit"))
	rucksack.assertRefused(http.StatusUnprocessableEntity, "octo/skills does not offer a skill named 'over-deep'.",
		"POST", skillSourcesPath, importBody(t, "octo/skills", "", "over-deep"))
	rucksack.assertRefused(http.StatusConflict,
		"octo/skills holds more than one skill named 'twin' (skills/a/twin, skills/b/twin). They would flatten onto the same directory.",
		"POST", skillSourcesPath, importBody(t, "octo/skills", "twins", "twin"))
	rucksack.assertStoredPaths()

	rucksack.imported("tdd")
	rucksack.assertRefused(http.StatusConflict, "octo/skills is already imported. Update that source instead, or remove it first.",
		"POST", skillSourcesPath, importBody(t, "octo/skills", "", "research"))
}

func TestAnUpdateMirrorsAddsChangesAndDeletionsAndDropsASkillUpstreamRemoved(t *testing.T) {
	rucksack := importing(t)
	source := rucksack.imported("research", "tdd", "tdd-course")
	changed := skilltest.RepoFilesWithout("skills/engineering/research/", "skills/engineering/tdd/references/")
	changed["skills/engineering/tdd/SKILL.md"] = "tdd, second edition"
	changed["skills/engineering/tdd/examples/first.md"] = "new upstream"
	rucksack.upstream.Publish(skilltest.OwnerRepo, "HEAD",
		skilltest.TarballOf(skilltest.FileMembers("octo-skills-abcdef0123", changed)))

	report := rucksack.updated(source, "research", "tdd", "grilling")

	if report.FilesAdded != 2 || report.FilesUpdated != 1 || report.FilesRemoved != 3 || report.ImportedSHA != "abcdef0123" {
		t.Errorf("report = %+v", report)
	}
	if !reflect.DeepEqual(report.SkillsAdded, []string{"grilling"}) || !reflect.DeepEqual(report.SkillsUnticked, []string{"tdd-course"}) ||
		!reflect.DeepEqual(report.SkillsRemoved, []string{"research"}) {
		t.Errorf("skills added %q, unticked %q, removed %q", report.SkillsAdded, report.SkillsUnticked, report.SkillsRemoved)
	}
	rucksack.assertStoredPaths("shared skills/grilling/SKILL.md", "shared skills/tdd/SKILL.md", "shared skills/tdd/examples/first.md")
	if got := rucksack.textOf("shared", "skills/tdd/SKILL.md"); got != "tdd, second edition" {
		t.Errorf("updated text = %q", got)
	}
	after := report.Rucksack.SkillSources
	if len(after) != 1 || after[0].ImportedSHA != "abcdef0123" || !slices.Equal(after[0].picks(), []string{"grilling present", "tdd present"}) {
		t.Errorf("source after the update = %+v", after)
	}
	if *rucksack.changes != 2 {
		t.Errorf("change hook ran %d times, want twice", *rucksack.changes)
	}
	wantRequests := []string{"/octo/skills/legacy.tar.gz/HEAD", "/octo/skills/legacy.tar.gz/HEAD"}
	gotRequests := []string{}
	for _, request := range rucksack.upstream.Requests() {
		gotRequests = append(gotRequests, request.Path)
	}
	if !slices.Equal(gotRequests, wantRequests) {
		t.Errorf("upstream requests = %q, want %q", gotRequests, wantRequests)
	}
}

func TestAnUpdateFollowsTheTrackedRefAndReportsNothingWhenUpstreamStoodStill(t *testing.T) {
	rucksack := importing(t)
	rucksack.upstream.PublishFiles("v1", skilltest.RepoFiles())
	rucksack.sendFitting(http.StatusCreated, "POST", skillSourcesPath, skillSourcesPath, importBody(t, "octo/skills", "v1", "tdd"))
	source := rucksack.skillSources()[0]

	report := rucksack.updated(source, "tdd")

	if report.FilesAdded+report.FilesUpdated+report.FilesRemoved != 0 || report.ImportedSHA != "9f1c2ab" ||
		len(report.SkillsAdded)+len(report.SkillsUnticked)+len(report.SkillsRemoved) != 0 {
		t.Fatalf("report = %+v, want no change", report)
	}
	if requests := rucksack.upstream.Requests(); requests[len(requests)-1].Path != "/octo/skills/legacy.tar.gz/v1" {
		t.Fatalf("the update asked for %s, want the tracked ref", requests[len(requests)-1].Path)
	}
}

func TestAnUpdateThatCollidesIsRefusedWholeAndChangesNothing(t *testing.T) {
	rucksack := importing(t)
	source := rucksack.imported("tdd")
	rucksack.create("claude", "skills/grilling/mine.md", "mine")
	changed := skilltest.RepoFilesWith(map[string]string{"skills/engineering/tdd/SKILL.md": "tdd, second edition"})
	rucksack.upstream.PublishFiles("HEAD", changed)

	rucksack.assertRefused(http.StatusConflict,
		"These files already exist and are not this update's to replace: skills/grilling/mine.md",
		"POST", sourceAt(source, "/update"), namesBody(t, "tdd", "grilling"))

	rucksack.assertStoredPaths("claude skills/grilling/mine.md", "shared skills/tdd/SKILL.md", "shared skills/tdd/references/loop.md")
	if got := rucksack.textOf("shared", "skills/tdd/SKILL.md"); got == "tdd, second edition" {
		t.Fatal("a refused update still rewrote a file")
	}
	if picks := rucksack.skillSources()[0].picks(); !slices.Equal(picks, []string{"tdd present"}) {
		t.Fatalf("picks after a refused update = %q", picks)
	}
}

func TestUpdateRefusals(t *testing.T) {
	rucksack := importing(t)
	source := rucksack.imported("tdd")

	rucksack.assertRefused(http.StatusNotFound, "No such skill source.", "POST", skillSourcesPath+"/999/update", namesBody(t, "tdd"))
	rucksack.assertInvalidInput("POST", skillSourcesPath+"/abc/update", namesBody(t, "tdd"), "source_id")
	rucksack.assertInvalidInput("POST", sourceAt(source, "/update"), `{"skill_names":[]}`, "skill_names")
	rucksack.assertInvalidInput("POST", sourceAt(source, "/update"), `{}`, "skill_names")
	rucksack.assertRefused(http.StatusUnprocessableEntity, "octo/skills does not offer a skill named 'no-such'.",
		"POST", sourceAt(source, "/update"), namesBody(t, "tdd", "no-such"))
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'Data_Science' cannot be imported as a skill: a skill's directory name becomes its '/' command, so it must be "+
			"lowercase letters, digits and hyphens, starting with a letter or a digit.",
		"POST", sourceAt(source, "/update"), namesBody(t, "tdd", "Data_Science"))
	rucksack.assertStoredPaths("shared skills/tdd/SKILL.md", "shared skills/tdd/references/loop.md")
}

func TestRemovingASourceRemovesItsSkills(t *testing.T) {
	rucksack := importing(t)
	source := rucksack.imported("tdd", "research")
	rucksack.create("shared", "skills/mine/SKILL.md", "mine")

	rucksack.sendFitting(http.StatusNoContent, "DELETE", sourcePath, sourceAt(source, ""), "")

	rucksack.assertStoredPaths("shared skills/mine/SKILL.md")
	if sources := rucksack.skillSources(); len(sources) != 0 {
		t.Fatalf("sources = %+v, want none", sources)
	}
	if *rucksack.changes != 3 {
		t.Fatalf("change hook ran %d times, want three", *rucksack.changes)
	}
	rucksack.assertRefused(http.StatusNotFound, "No such skill source.", "DELETE", sourceAt(source, ""), "")
	rucksack.assertInvalidInput("DELETE", skillSourcesPath+"/abc", "", "source_id")
	rucksack.sendFitting(http.StatusCreated, "POST", skillSourcesPath, skillSourcesPath, importBody(t, "octo/skills", "", "tdd"))
}

func TestWithAGateThatDeniesEverythingTheSkillEndpointsAnswerBadGatewayAndNothingElseBreaks(t *testing.T) {
	rucksack := loggedInWithClient(t, skilltest.ClientBehindAGateThatDeniesGitHub())
	rucksack.withImportedSkill("octo/skills", "shared", "skills/tdd/SKILL.md")
	source := rucksack.skillSources()[0]

	for _, call := range [][3]string{
		{"GET", offeredAt("octo/skills", ""), ""},
		{"POST", skillSourcesPath, importBody(t, "new/skills", "", "tdd")},
		{"POST", sourceAt(source, "/update"), namesBody(t, "tdd")},
	} {
		answer := rucksack.send(call[0], call[1], call[2])
		if answer.Status != http.StatusBadGateway || !strings.Contains(answer.Body, "Could not reach GitHub to fetch") ||
			!strings.Contains(answer.Body, "not on the outbound list") {
			t.Errorf("%s %s: %d %s, want a 502 naming the outbound list", call[0], call[1], answer.Status, answer.Body)
		}
	}

	rucksack.create("shared", "notes.md", "still writable")
	rucksack.assertStoredPaths("shared notes.md", "shared skills/tdd/SKILL.md")
	if sources := rucksack.skillSources(); len(sources) != 1 || sources[0].OwnerRepo != "octo/skills" {
		t.Fatalf("sources = %+v", sources)
	}
	rucksack.sendFitting(http.StatusNoContent, "DELETE", sourcePath, sourceAt(source, ""), "")
	rucksack.assertStoredPaths("shared notes.md")
}

func TestEverySkillSourceRouteNeedsASession(t *testing.T) {
	rucksack := importing(t)
	for _, call := range [][2]string{
		{"GET", offeredAt("octo/skills", "")},
		{"POST", skillSourcesPath},
		{"POST", skillSourcesPath + "/1/update"},
		{"DELETE", skillSourcesPath + "/1"},
	} {
		if answer := rucksack.server.Send(call[0], call[1], `{}`); answer.Status != http.StatusUnauthorized && answer.Status != http.StatusForbidden {
			t.Errorf("%s %s without a session: %d", call[0], call[1], answer.Status)
		}
	}
	if requests := rucksack.upstream.Requests(); len(requests) != 0 {
		t.Fatalf("upstream saw %+v without a session", requests)
	}
}
