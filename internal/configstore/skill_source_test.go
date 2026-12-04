package configstore_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/configstore"
)

func tddImport() configstore.SkillImport {
	return configstore.SkillImport{
		OwnerRepo:        "example/skills",
		TrackedRef:       "main",
		ImportedSHA:      "9f1c2ab",
		PickedSkillNames: []string{"tdd"},
		Files:            map[string]string{"skills/tdd/SKILL.md": "tdd", "skills/tdd/references/loop.md": "loop"},
	}
}

func (f *fixture) importSkills(t *testing.T, incoming configstore.SkillImport) configstore.SkillSource {
	t.Helper()
	if err := f.config.ImportSkills(context.Background(), incoming); err != nil {
		t.Fatalf("ImportSkills(%s): %v", incoming.OwnerRepo, err)
	}
	sources, err := f.config.SkillSources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range sources {
		if source.OwnerRepo == incoming.OwnerRepo {
			return source
		}
	}
	t.Fatalf("no source %s after its import", incoming.OwnerRepo)
	return configstore.SkillSource{}
}

func TestImportedSkillsLandInTheSharedSectionUnderTheirSource(t *testing.T) {
	f := newFixture(t)
	before := time.Now().Add(-time.Second)
	source := f.importSkills(t, tddImport())

	f.assertStored(t, "shared skills/tdd/SKILL.md = tdd", "shared skills/tdd/references/loop.md = loop")
	f.assertChanges(t, 1)
	if source.TrackedRef != "main" || source.ImportedSHA != "9f1c2ab" || !slices.Equal(source.PickedSkillNames, []string{"tdd"}) {
		t.Fatalf("source = %+v", source)
	}
	if source.ImportedAt.Before(before) || source.ImportedAt.After(time.Now().Add(time.Second)) {
		t.Fatalf("imported at %v, want now", source.ImportedAt)
	}
	imported, err := f.config.ImportedSkills(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := configstore.ReadOnlyReason("skills/tdd/SKILL.md", "shared", imported); got != importedTddReason {
		t.Fatalf("read-only reason = %q", got)
	}
	if got := configstore.ReadOnlyReason("skills/tdd/notes.md", "claude", imported); got != importedTddShadowReason {
		t.Fatalf("shadow reason = %q", got)
	}
}

func TestARepositoryIsImportedOnce(t *testing.T) {
	f := newFixture(t)
	f.importSkills(t, tddImport())
	again := tddImport()
	again.PickedSkillNames = []string{"research"}
	again.Files = map[string]string{"skills/research/SKILL.md": "research"}

	err := f.config.ImportSkills(context.Background(), again)

	assertRefused(t, err, http.StatusConflict,
		"example/skills is already imported. Update that source instead, or remove it first.")
	f.assertChanges(t, 1)
}

func TestAnImportIsRefusedWholeWhenAnySectionHoldsAFileUnderAPickedSkill(t *testing.T) {
	f := newFixture(t)
	f.create(t, "pi", "skills/research/notes.md", "mine")
	f.create(t, "shared", "skills/tdd/SKILL.md", "mine")
	incoming := tddImport()
	incoming.PickedSkillNames = []string{"grilling", "research", "tdd"}
	incoming.Files["skills/grilling/SKILL.md"] = "grilling"
	incoming.Files["skills/research/SKILL.md"] = "research"

	err := f.config.ImportSkills(context.Background(), incoming)

	assertRefused(t, err, http.StatusConflict,
		"These files already exist and are not this import's to replace: skills/research/notes.md, skills/tdd/SKILL.md")
	f.assertStored(t, "pi skills/research/notes.md = mine", "shared skills/tdd/SKILL.md = mine")
	if sources, _ := f.config.SkillSources(context.Background()); len(sources) != 0 {
		t.Fatalf("sources = %+v, want none after a refused import", sources)
	}
}

func TestASkillAnotherSourceHoldsIsNotThisImportsToReplace(t *testing.T) {
	f := newFixture(t)
	f.importSkills(t, tddImport())
	other := tddImport()
	other.OwnerRepo = "other/skills"

	err := f.config.ImportSkills(context.Background(), other)

	assertRefused(t, err, http.StatusConflict,
		"These files already exist and are not this import's to replace: skills/tdd/SKILL.md, skills/tdd/references/loop.md")
}

func TestSkillRowsNameTheHolderOfEveryFileUnderSkills(t *testing.T) {
	f := newFixture(t)
	source := f.importSkills(t, tddImport())
	f.create(t, "codex", "skills/mine/SKILL.md", "mine")
	f.create(t, "shared", "notes.md", "notes")

	rows, err := f.config.SkillRows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []configstore.SkillRow{
		{Path: "skills/mine/SKILL.md", Section: "codex"},
		{Path: "skills/tdd/SKILL.md", Section: "shared", SourceID: source.ID, OwnerRepo: "example/skills"},
		{Path: "skills/tdd/references/loop.md", Section: "shared", SourceID: source.ID, OwnerRepo: "example/skills"},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows:\n got  %+v\n want %+v", rows, want)
	}
}

func TestAMirrorAddsChangesAndDeletesFilesAndEmptiesDroppedSkills(t *testing.T) {
	f := newFixture(t)
	incoming := tddImport()
	incoming.PickedSkillNames = []string{"research", "tdd"}
	incoming.Files["skills/research/SKILL.md"] = "research"
	source := f.importSkills(t, incoming)

	report, err := f.config.MirrorSkillSource(context.Background(), source.ID, func(recorded configstore.SkillSource) (configstore.SkillMirror, error) {
		if !slices.Equal(recorded.PickedSkillNames, []string{"research", "tdd"}) {
			t.Errorf("recorded picks = %v", recorded.PickedSkillNames)
		}
		return configstore.SkillMirror{
			MirroredDirectories: []string{"skills/tdd", "skills/grilling"},
			Files: map[string]string{
				"skills/tdd/SKILL.md":      "tdd v2",
				"skills/tdd/added.md":      "added",
				"skills/grilling/SKILL.md": "grilling",
			},
			EmptiedSkillNames: []string{"research"},
			PickedSkillNames:  []string{"grilling", "tdd"},
			ImportedSHA:       "abcdef0",
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := (configstore.MirrorReport{FilesAdded: 2, FilesUpdated: 1, FilesRemoved: 2, ImportedSHA: "abcdef0"}); report != want {
		t.Fatalf("report = %+v, want %+v", report, want)
	}
	f.assertStored(t, "shared skills/grilling/SKILL.md = grilling", "shared skills/tdd/SKILL.md = tdd v2", "shared skills/tdd/added.md = added")
	f.assertChanges(t, 2)
	after, _, _ := f.config.SkillSource(context.Background(), source.ID)
	if after.ImportedSHA != "abcdef0" || !slices.Equal(after.PickedSkillNames, []string{"grilling", "tdd"}) {
		t.Fatalf("source after the mirror = %+v", after)
	}
	imported, _ := f.config.ImportedSkills(context.Background())
	if _, held := imported["skills/grilling"]; !held {
		t.Fatal("the files a mirror adds do not belong to the source")
	}
}

func TestAMirrorWithoutAResolvedCommitKeepsTheRecordedOne(t *testing.T) {
	f := newFixture(t)
	source := f.importSkills(t, tddImport())

	report, err := f.config.MirrorSkillSource(context.Background(), source.ID, func(configstore.SkillSource) (configstore.SkillMirror, error) {
		return configstore.SkillMirror{
			MirroredDirectories: []string{"skills/tdd"},
			Files:               tddImport().Files,
			PickedSkillNames:    []string{"tdd"},
		}, nil
	})

	if err != nil || report != (configstore.MirrorReport{ImportedSHA: "9f1c2ab"}) {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
}

func TestAMirrorIsRefusedWholeWhenAnotherHolderSitsInAMirroredDirectory(t *testing.T) {
	f := newFixture(t)
	source := f.importSkills(t, tddImport())
	f.create(t, "claude", "skills/grilling/mine.md", "mine")

	_, err := f.config.MirrorSkillSource(context.Background(), source.ID, func(configstore.SkillSource) (configstore.SkillMirror, error) {
		return configstore.SkillMirror{
			MirroredDirectories: []string{"skills/tdd", "skills/grilling"},
			Files:               map[string]string{"skills/tdd/SKILL.md": "tdd v2", "skills/grilling/SKILL.md": "grilling"},
			PickedSkillNames:    []string{"grilling", "tdd"},
		}, nil
	})

	assertRefused(t, err, http.StatusConflict,
		"These files already exist and are not this update's to replace: skills/grilling/mine.md")
	f.assertStored(t, "claude skills/grilling/mine.md = mine",
		"shared skills/tdd/SKILL.md = tdd", "shared skills/tdd/references/loop.md = loop")
	f.assertChanges(t, 2)
}

func TestAMirrorThePlanRefusesChangesNothing(t *testing.T) {
	f := newFixture(t)
	source := f.importSkills(t, tddImport())
	planFailure := errors.New("plan failed")

	_, err := f.config.MirrorSkillSource(context.Background(), source.ID, func(configstore.SkillSource) (configstore.SkillMirror, error) {
		return configstore.SkillMirror{}, planFailure
	})

	if !errors.Is(err, planFailure) {
		t.Fatalf("error = %v, want the plan's", err)
	}
	f.assertChanges(t, 1)
}

func TestAMirrorOfAnUnknownSourceIsNotFound(t *testing.T) {
	f := newFixture(t)
	_, err := f.config.MirrorSkillSource(context.Background(), 7, func(configstore.SkillSource) (configstore.SkillMirror, error) {
		t.Fatal("the plan ran for a source that does not exist")
		return configstore.SkillMirror{}, nil
	})
	assertRefused(t, err, http.StatusNotFound, "No such skill source.")
}

func TestRemovingASourceRemovesItsFilesAndNothingElse(t *testing.T) {
	f := newFixture(t)
	source := f.importSkills(t, tddImport())
	f.create(t, "shared", "skills/mine/SKILL.md", "mine")

	if err := f.config.RemoveSkillSource(context.Background(), source.ID); err != nil {
		t.Fatal(err)
	}

	f.assertStored(t, "shared skills/mine/SKILL.md = mine")
	f.assertChanges(t, 3)
	if _, found, _ := f.config.SkillSource(context.Background(), source.ID); found {
		t.Fatal("the source is still there")
	}
	assertRefused(t, f.config.RemoveSkillSource(context.Background(), source.ID), http.StatusNotFound, "No such skill source.")
	f.assertChanges(t, 3)
}

func TestRemovingASourceThatHoldsNoFilesChangesNoPayload(t *testing.T) {
	f := newFixture(t)
	f.importSkillFiles(t, "example/skills", "shared")
	sources, _ := f.config.SkillSources(context.Background())

	if err := f.config.RemoveSkillSource(context.Background(), sources[0].ID); err != nil {
		t.Fatal(err)
	}
	f.assertChanges(t, 0)
}
