package skillimport_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/skillimport"
	"github.com/sspross/customcode-go/internal/skillimport/skilltest"
)

func TestAvailabilityNamesWhoHoldsASkillDirectoryInAnySection(t *testing.T) {
	rows := []configstore.SkillRow{
		{Path: "skills/grilling/SKILL.md", Section: "pi"},
		{Path: "skills/research/SKILL.md", Section: "shared", SourceID: 4, OwnerRepo: "other/skills"},
		{Path: "skills/tdd/SKILL.md", Section: "shared", SourceID: 7, OwnerRepo: "octo/skills"},
		{Path: "skills/loose-file", Section: "shared"},
	}

	got := skillimport.Availabilities([]string{"Data_Science", "grilling", "loose-file", "planning", "research", "tdd"}, rows, 7)

	nameProblem := "a skill's directory name becomes its '/' command, so it must be lowercase letters, digits and hyphens, starting with a letter or a digit"
	want := map[string]skillimport.Availability{
		"Data_Science": {Directory: "skills/Data_Science", Reason: "'Data_Science' cannot be a skill here: " + nameProblem + "."},
		"grilling": {Directory: "skills/grilling", NameUsable: true, Holder: &skillimport.SkillHolder{Kind: "hand-written"},
			Reason: "skills/grilling is already a skill you wrote. Delete or rename it to make room for upstream's."},
		"loose-file": {Directory: "skills/loose-file", NameUsable: true},
		"planning":   {Directory: "skills/planning", NameUsable: true},
		"research": {Directory: "skills/research", NameUsable: true, Holder: &skillimport.SkillHolder{Kind: "source", OwnerRepo: "other/skills"},
			Reason: "skills/research is already held by the skills imported from other/skills. Remove that source, or the skill from it, to make room."},
		"tdd": {Directory: "skills/tdd", NameUsable: true},
	}
	if !reflect.DeepEqual(got, want) {
		for name := range want {
			if !reflect.DeepEqual(got[name], want[name]) {
				t.Errorf("%s:\n got  %+v\n want %+v", name, got[name], want[name])
			}
		}
	}
	withoutAsker := skillimport.Availabilities([]string{"tdd"}, rows, 0)
	if holder := withoutAsker["tdd"].Holder; holder == nil || holder.OwnerRepo != "octo/skills" {
		t.Fatalf("with no asking source, tdd is held by %+v", holder)
	}
}

func TestAnImportPlanFlattensEachPickedSkillOntoItsOwnDirectory(t *testing.T) {
	archive := fetchedFiles(t, skilltest.RepoFilesWith(map[string]string{"skills/engineering/tdd/CRLF.md": "a\r\nb\n"}))

	plan, err := archive.PlanImport([]string{"tdd", "planning", "tdd", "shipping"})
	if err != nil {
		t.Fatal(err)
	}

	repo := skilltest.RepoFiles()
	want := configstore.SkillImport{
		OwnerRepo:        "octo/skills",
		TrackedRef:       "main",
		ImportedSHA:      "9f1c2ab",
		PickedSkillNames: []string{"planning", "shipping", "tdd"},
		Files: map[string]string{
			"skills/planning/SKILL.md":      repo[".agents/skills/planning/SKILL.md"],
			"skills/shipping/SKILL.md":      repo["plugins/release/skills/shipping/SKILL.md"],
			"skills/tdd/SKILL.md":           repo["skills/engineering/tdd/SKILL.md"],
			"skills/tdd/references/loop.md": repo["skills/engineering/tdd/references/loop.md"],
			"skills/tdd/CRLF.md":            "a\r\nb\n",
		},
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan:\n got  %+v\n want %+v", plan, want)
	}
}

func TestARootSkillCarriesTheWholeRepository(t *testing.T) {
	archive := fetchedFiles(t, map[string]string{"SKILL.md": skillFile("name: toolkit"), "docs/a.md": "a"})
	plan, err := archive.PlanImport([]string{"toolkit"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"skills/toolkit/SKILL.md": skillFile("name: toolkit"), "skills/toolkit/docs/a.md": "a"}
	if !reflect.DeepEqual(plan.Files, want) {
		t.Fatalf("files = %v, want %v", plan.Files, want)
	}
}

func TestImportPlanRefusals(t *testing.T) {
	nameProblem := "a skill's directory name becomes its '/' command, so it must be lowercase letters, digits and hyphens, starting with a letter or a digit"
	archive := fetchedFiles(t, skilltest.RepoFilesWith(map[string]string{
		"skills/a/twin/SKILL.md": "x",
		"skills/b/twin/SKILL.md": "x",
	}))

	_, err := archive.PlanImport(nil)
	assertRefused(t, err, http.StatusUnprocessableEntity, "Tick at least one skill to import.")

	_, err = archive.PlanImport([]string{"tdd", "internal-audit"})
	assertRefused(t, err, http.StatusUnprocessableEntity, "octo/skills does not offer a skill named 'internal-audit'.")

	_, err = archive.PlanImport([]string{"Data_Science"})
	assertRefused(t, err, http.StatusUnprocessableEntity, "'Data_Science' cannot be imported as a skill: "+nameProblem+".")

	_, err = archive.PlanImport([]string{"twin"})
	assertRefused(t, err, http.StatusConflict,
		"octo/skills holds more than one skill named 'twin' (skills/a/twin, skills/b/twin). They would flatten onto the same directory.")

	_, err = fetchedFiles(t, map[string]string{
		"x/SKILL.md":            "x",
		"x/" + repeat("n", 495): "fits upstream, not below skills/",
	}).PlanImport([]string{"x"})
	assertRefused(t, err, http.StatusUnprocessableEntity,
		"'skills/x/"+repeat("n", 495)+"' cannot be stored: path is longer than 500 characters.")
}

func TestAnUpdatePlanMirrorsKeptSkillsAndEmptiesDroppedAndUntickedOnes(t *testing.T) {
	archive := fetchedFiles(t, skilltest.RepoFilesWithout("skills/engineering/research/"))

	plan, err := archive.PlanUpdate([]string{"research", "tdd", "tdd-course"}, []string{"tdd", "research", "grilling"})
	if err != nil {
		t.Fatal(err)
	}

	repo := skilltest.RepoFiles()
	want := skillimport.UpdatePlan{
		Mirror: configstore.SkillMirror{
			MirroredDirectories: []string{"skills/grilling", "skills/tdd"},
			Files: map[string]string{
				"skills/grilling/SKILL.md":      repo["skills/productivity/deep/grilling/SKILL.md"],
				"skills/tdd/SKILL.md":           repo["skills/engineering/tdd/SKILL.md"],
				"skills/tdd/references/loop.md": repo["skills/engineering/tdd/references/loop.md"],
			},
			EmptiedSkillNames: []string{"research", "tdd-course"},
			PickedSkillNames:  []string{"grilling", "tdd"},
			ImportedSHA:       "9f1c2ab",
		},
		SkillsAdded:    []string{"grilling"},
		SkillsUnticked: []string{"tdd-course"},
		SkillsRemoved:  []string{"research"},
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan:\n got  %+v\n want %+v", plan, want)
	}
}

func TestAnUpdateJudgesOnlyNewlyTickedNamesByTheNameRule(t *testing.T) {
	archive := fetchedFiles(t, skilltest.RepoFiles())

	kept, err := archive.PlanUpdate([]string{"Data_Science"}, []string{"Data_Science"})
	if err != nil || !reflect.DeepEqual(kept.Mirror.MirroredDirectories, []string{"skills/Data_Science"}) {
		t.Fatalf("an earlier import with a now-unusable name: plan = %+v, err = %v", kept, err)
	}

	_, err = archive.PlanUpdate([]string{"tdd"}, []string{"tdd", "Data_Science"})
	assertRefused(t, err, http.StatusUnprocessableEntity,
		"'Data_Science' cannot be imported as a skill: a skill's directory name becomes its '/' command, "+
			"so it must be lowercase letters, digits and hyphens, starting with a letter or a digit.")
}

func TestUpdatePlanRefusals(t *testing.T) {
	archive := fetchedFiles(t, skilltest.RepoFilesWith(map[string]string{"skills/other/tdd/SKILL.md": "x"}))

	_, err := archive.PlanUpdate([]string{"tdd"}, nil)
	assertRefused(t, err, http.StatusUnprocessableEntity, "Tick at least one skill to keep. Removing the source is the other action.")

	_, err = archive.PlanUpdate([]string{"research"}, []string{"research", "no-such"})
	assertRefused(t, err, http.StatusUnprocessableEntity, "octo/skills does not offer a skill named 'no-such'.")

	_, err = archive.PlanUpdate([]string{"tdd"}, []string{"tdd"})
	assertRefused(t, err, http.StatusConflict,
		"octo/skills now holds more than one skill named 'tdd' (skills/engineering/tdd, skills/other/tdd). They would flatten onto the same directory.")
}

func TestPickStatesTellWhetherAPickedSkillStillHoldsFiles(t *testing.T) {
	source := configstore.SkillSource{ID: 7, PickedSkillNames: []string{"tdd", "research", "td"}}
	rows := []configstore.SkillRow{
		{Path: "skills/tdd/SKILL.md", Section: "shared", SourceID: 7},
		{Path: "skills/research/SKILL.md", Section: "shared", SourceID: 4},
	}
	want := []skillimport.PickState{
		{Name: "research", Directory: "skills/research", State: "missing"},
		{Name: "td", Directory: "skills/td", State: "missing"},
		{Name: "tdd", Directory: "skills/tdd", State: "present"},
	}
	if got := skillimport.PickStates(source, rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("pick states = %+v, want %+v", got, want)
	}
}
