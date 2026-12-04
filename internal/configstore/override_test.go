package configstore_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
)

func TestOverrideCopiesOneSharedFileIntoTheHarnessSection(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "commands/review.md", "review")

	landing, err := fixture.config.Override(background, "commands/review.md", configstore.UnitFile, "pi")

	if err != nil {
		t.Fatalf("Override: %v", err)
	}
	if want := (configstore.Overridden{Section: "pi", Path: "commands/review.md"}); landing != want {
		t.Fatalf("landing = %+v, want %+v", landing, want)
	}
	fixture.assertStored(t, "pi commands/review.md = review", "shared commands/review.md = review")
	fixture.assertChanges(t, 2)
}

func TestOverrideOfASkillCopiesEveryFileBeneathItAndLandsOnItsSkillFile(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/SKILL.md", "skill")
	fixture.create(t, "shared", "skills/mine/docs/a.md", "a")
	fixture.create(t, "shared", "skills/mine/A-first.md", "first by name")
	fixture.create(t, "shared", "skills/mine-too/SKILL.md", "another skill")
	fixture.insertUnchecked(t, "shared", "skills/Mine/SKILL.md", "another letter case")

	landing, err := fixture.config.Override(background, "skills/mine", configstore.UnitSkill, "codex")

	if err != nil {
		t.Fatalf("Override: %v", err)
	}
	if want := (configstore.Overridden{Section: "codex", Path: "skills/mine/SKILL.md"}); landing != want {
		t.Fatalf("landing = %+v, want %+v", landing, want)
	}
	fixture.assertStored(t,
		"shared skills/Mine/SKILL.md = another letter case",
		"shared skills/mine-too/SKILL.md = another skill",
		"codex skills/mine/A-first.md = first by name",
		"shared skills/mine/A-first.md = first by name",
		"codex skills/mine/SKILL.md = skill",
		"shared skills/mine/SKILL.md = skill",
		"codex skills/mine/docs/a.md = a",
		"shared skills/mine/docs/a.md = a",
	)
	fixture.assertChanges(t, 5)
}

func TestOverrideOfASkillWithoutASkillFileLandsOnItsFirstCopiedFile(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/notes.md", "notes")
	fixture.create(t, "shared", "skills/mine/docs/a.md", "a")

	landing, err := fixture.config.Override(background, "skills/mine", configstore.UnitSkill, "claude")

	if err != nil {
		t.Fatalf("Override: %v", err)
	}
	if want := (configstore.Overridden{Section: "claude", Path: "skills/mine/docs/a.md"}); landing != want {
		t.Fatalf("landing = %+v, want %+v", landing, want)
	}
}

func TestOverrideRefusedPartWayLeavesNoRowBehind(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/SKILL.md", "skill")
	fixture.create(t, "shared", "skills/mine/a.md", "a")
	fixture.create(t, "shared", "skills/mine/z.md", "z")
	fixture.create(t, "pi", "skills/mine/z.md", "pi holds the last one already")

	_, err := fixture.config.Override(background, "skills/mine", configstore.UnitSkill, "pi")

	assertRefused(t, err, 409, "skills/mine/z.md already exists in the Config Dir.")
	fixture.assertStored(t,
		"shared skills/mine/SKILL.md = skill",
		"shared skills/mine/a.md = a",
		"pi skills/mine/z.md = pi holds the last one already",
		"shared skills/mine/z.md = z",
	)
	fixture.assertChanges(t, 4)
}

func TestOverrideRefusedByTheContentGuardPartWayLeavesNoRowBehind(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/SKILL.md", "skill")
	fixture.create(t, "shared", "skills/mine/z.md", "refused in a harness section")
	fixture.config.GuardContent(refuseContentNamed("refused in a harness section"))

	_, err := fixture.config.Override(background, "skills/mine", configstore.UnitSkill, "pi")

	assertRefused(t, err, 422, refusingGuardSentence)
	fixture.assertStored(t,
		"shared skills/mine/SKILL.md = skill",
		"shared skills/mine/z.md = refused in a harness section",
	)
}

func TestOverrideRefusals(t *testing.T) {
	wholeSkillOnly := "skills/mine/SKILL.md is part of skills/mine, and a skill is overridden whole, never file " +
		"by file: a Harness's skill directory replaces the shared skill of that name entirely, so copying this " +
		"one file would leave the Harness holding a skill with the rest of its files missing. Override " +
		"skills/mine instead."
	cases := []struct {
		name    string
		path    string
		unit    configstore.OverrideUnit
		section string
		status  int
		want    string
	}{
		{"the section holds the path already", "AGENTS.md", "file", "claude", 409, "AGENTS.md already exists in the Config Dir."},
		{"into shared itself", "AGENTS.md", "file", "shared", 409, "AGENTS.md already exists in the Config Dir."},
		{"a file customcode owns in a harness section", "CUSTOMCODE.md", "file", "pi", 403, customcodeShadowReason},
		{"a file of a skill customcode owns", "skills/customcode-notebook/SKILL.md", "file", "pi", 403, notebookFileShadowReason},
		{"a skill customcode owns", "skills/customcode-notebook", "skill", "pi", 403, notebookFileShadowReason},
		{"an imported skill", "skills/tdd", "skill", "claude", 403, importedTddShadowReason},
		{"a file of an imported skill", "skills/tdd/SKILL.md", "file", "claude", 403, importedTddShadowReason},
		{"one file of a hand-written skill", "skills/mine/SKILL.md", "file", "claude", 422, wholeSkillOnly},
		{"a file shared does not hold", "missing.md", "file", "claude", 404, "No such file in the Config Dir."},
		{"a file only a harness section holds", "CLAUDE.md", "file", "pi", 404, "No such file in the Config Dir."},
		{"a skill shared does not hold", "skills/absent", "skill", "claude", 404, "No such directory in the Config Dir."},
		{"a skill named in other letter case", "skills/MINE", "skill", "claude", 404, "No such directory in the Config Dir."},
		{"a directory that is no skill", "commands", "skill", "claude", 404, "No such directory in the Config Dir."},
		{"a directory inside a skill", "skills/mine/docs", "skill", "claude", 404, "No such directory in the Config Dir."},
		{"a unit that does not exist", "AGENTS.md", "directory", "pi", 422, "'directory' is not a unit an override can copy; it is file or skill."},
		{"a section that does not exist", "commands/review.md", "file", "cursor", 422, "'cursor' is not a section of the Config Dir."},
	}
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "shared words")
	fixture.create(t, "claude", "AGENTS.md", "claude words")
	fixture.create(t, "claude", "CLAUDE.md", "claude only")
	fixture.create(t, "shared", "commands/review.md", "review")
	fixture.create(t, "shared", "skills/mine/SKILL.md", "skill")
	fixture.create(t, "shared", "skills/mine/docs/a.md", "a")
	fixture.insertUnchecked(t, "shared", "skills/customcode-notebook/SKILL.md", "notebook")
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	before := fixture.stored(t)
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			_, err := fixture.config.Override(background, each.path, each.unit, each.section)
			assertRefused(t, err, each.status, each.want)
		})
	}
	fixture.assertStored(t, before...)
	fixture.assertChanges(t, 6)
}
