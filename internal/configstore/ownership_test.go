package configstore_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
)

func TestReadOnlyReasonOfDeployOwnedPaths(t *testing.T) {
	antigravityShadow := "rules/customcode.md is customcode's own file, deploy-owned in the Antigravity only " +
		"section. No other section may hold that path: it would override customcode's copy for one Harness, " +
		"and no release could correct what it says."
	piShadow := "APPEND_SYSTEM.md is customcode's own file, deploy-owned in the Pi only section. No other " +
		"section may hold that path: it would override customcode's copy for one Harness, and no release " +
		"could correct what it says."
	parcelShadow := "skills/customcode-parcel/references/api.md is customcode's own file, deploy-owned in the " +
		"Shared section. No other section may hold that path: it would override customcode's copy for one " +
		"Harness, and no release could correct what it says."
	cases := []struct {
		name    string
		path    string
		section string
		want    string
	}{
		{"claude owns its copy", "CUSTOMCODE.md", "claude", claudeReason},
		{"opencode owns its copy", "CUSTOMCODE.md", "opencode", opencodeReason},
		{"codex owns its copy", "CUSTOMCODE.md", "codex", codexReason},
		{"pi may not hold another harness's file", "CUSTOMCODE.md", "pi", customcodeShadowReason},
		{"antigravity may not hold it either", "CUSTOMCODE.md", "antigravity", customcodeShadowReason},
		{"shared may not shadow a harness file", "CUSTOMCODE.md", "shared", customcodeShadowReason},
		{"pi owns its system prompt part", "APPEND_SYSTEM.md", "pi", piReason},
		{"shared may not shadow pi's file", "APPEND_SYSTEM.md", "shared", piShadow},
		{"claude may not hold pi's file", "APPEND_SYSTEM.md", "claude", piShadow},
		{"antigravity owns its rule", "rules/customcode.md", "antigravity", antigravityReason},
		{"shared may not shadow the rule", "rules/customcode.md", "shared", antigravityShadow},
		{"the notebook skill is owned in shared", "skills/customcode-notebook/SKILL.md", "shared", notebookReason},
		{"the parcel skill is owned in shared", "skills/customcode-parcel/references/api.md", "shared", parcelReason},
		{"a harness may not shadow the notebook skill", "skills/customcode-notebook/SKILL.md", "claude", notebookFileShadowReason},
		{"a harness may not shadow the parcel skill", "skills/customcode-parcel/references/api.md", "codex", parcelShadow},
		{"a file the user owns", "CLAUDE.md", "claude", ""},
		{"settings are the user's", "settings.json", "shared", ""},
		{"a skill whose name only starts the same", "skills/customcode-notebook-extra/SKILL.md", "shared", ""},
		{"the same file name deeper in the tree", "docs/CUSTOMCODE.md", "shared", ""},
		{"a deploy-owned name in other letter case", "customcode.md", "shared", ""},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			if got := configstore.ReadOnlyReason(each.path, each.section, nil); got != each.want {
				t.Fatalf("ReadOnlyReason(%s, %s):\n got  %q\n want %q", each.path, each.section, got, each.want)
			}
		})
	}
}

func TestEveryDeployOwnedUnitOfTheHarnessFactsIsReadOnlyInItsSectionAndShadowedElsewhere(t *testing.T) {
	for _, unit := range harness.DeployOwnedUnits() {
		path := unit.Path
		if unit.IsDirectory {
			path += "SKILL.md"
		}
		if !configstore.IsDeployOwned(path) {
			t.Errorf("IsDeployOwned(%s) = false", path)
		}
		own := configstore.ReadOnlyReason(path, unit.Section, nil)
		if own == "" {
			t.Errorf("%s is writable in its own section %s", path, unit.Section)
		}
		for _, section := range harness.Sections() {
			reason := configstore.ReadOnlyReason(path, section, nil)
			if reason == "" {
				t.Errorf("%s is writable in section %s", path, section)
			}
		}
	}
}

func TestIsDeployOwnedIsBlindToTheSection(t *testing.T) {
	cases := map[string]bool{
		"CUSTOMCODE.md":                        true,
		"APPEND_SYSTEM.md":                     true,
		"rules/customcode.md":                  true,
		"skills/customcode-notebook/SKILL.md":  true,
		"skills/customcode-parcel/a/b.md":      true,
		"skills/customcode-notebook":           false,
		"skills/customcode-notebooks/SKILL.md": false,
		"settings.json":                        false,
		"statusline.py":                        false,
	}
	for path, want := range cases {
		if got := configstore.IsDeployOwned(path); got != want {
			t.Errorf("IsDeployOwned(%s) = %v, want %v", path, got, want)
		}
	}
}

func TestImportedSkillsIndexNamesTheRepositoryAndTheSectionOfEachImportedDirectory(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md", "skills/tdd/tests.md", "skills/grill/SKILL.md")
	fixture.importSkillFiles(t, "example/other", "shared", "skills/.licence")
	fixture.create(t, "shared", "skills/mine/SKILL.md", "mine")

	imported, err := fixture.config.ImportedSkills(context.Background())
	if err != nil {
		t.Fatalf("ImportedSkills: %v", err)
	}

	if len(imported) != 2 {
		t.Fatalf("imported = %v, want two directories", imported)
	}
	want := configstore.ImportedSkill{OwnerRepo: "example/skills", Section: "shared"}
	if imported["skills/tdd"] != want || imported["skills/grill"] != want {
		t.Fatalf("imported = %v", imported)
	}
}

func TestReadOnlyReasonOfImportedSkills(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	fixture.create(t, "shared", "skills/tdd-notes/SKILL.md", "mine")
	cases := []struct {
		name    string
		path    string
		section string
		want    string
	}{
		{"an imported file in its section", "skills/tdd/SKILL.md", "shared", importedTddReason},
		{"a new file under the imported directory", "skills/tdd/extra.md", "shared", importedTddReason},
		{"the directory itself", "skills/tdd", "shared", importedTddReason},
		{"a harness may not shadow an imported file", "skills/tdd/SKILL.md", "claude", importedTddShadowReason},
		{"a harness may not add a file under it", "skills/tdd/extra.md", "pi", importedTddShadowReason},
		{"a harness may not copy the directory", "skills/tdd", "codex", importedTddShadowReason},
		{"a skill whose name only starts the same", "skills/tdd-notes/SKILL.md", "shared", ""},
		{"the same name in other letter case", "skills/TDD/SKILL.md", "shared", ""},
		{"the same name under another root", "Skills/tdd/SKILL.md", "shared", ""},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			got, err := fixture.config.ReadOnlyReason(context.Background(), each.path, each.section)
			if err != nil {
				t.Fatalf("ReadOnlyReason: %v", err)
			}
			if got != each.want {
				t.Fatalf("ReadOnlyReason(%s, %s):\n got  %q\n want %q", each.path, each.section, got, each.want)
			}
		})
	}
}

func TestASkillImportedIntoAHarnessSectionIsShadowProtectedInShared(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "pi", "skills/tdd/SKILL.md")

	own, err := fixture.config.ReadOnlyReason(context.Background(), "skills/tdd/SKILL.md", "pi")
	if err != nil {
		t.Fatalf("ReadOnlyReason: %v", err)
	}
	shadow, err := fixture.config.ReadOnlyReason(context.Background(), "skills/tdd/SKILL.md", "shared")
	if err != nil {
		t.Fatalf("ReadOnlyReason: %v", err)
	}

	if own != importedTddReason {
		t.Fatalf("own reason = %q", own)
	}
	want := "skills/tdd was imported from example/skills into the Pi only section. No other section may hold " +
		"a file under it: it would override the imported skill for one Harness, and an imported skill is " +
		"read-only with no escape hatch. To change one, fork it upstream and import your fork."
	if shadow != want {
		t.Fatalf("shadow reason = %q", shadow)
	}
}

func TestRemovingASkillSourceTakesItsRowsWithIt(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	fixture.create(t, "shared", "CLAUDE.md", "mine")

	if _, err := fixture.db.ExecContext(context.Background(), "DELETE FROM skill_source"); err != nil {
		t.Fatalf("delete source: %v", err)
	}

	fixture.assertStored(t, "shared CLAUDE.md = mine")
}

func TestOfferOverride(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	cases := []struct {
		name    string
		path    string
		section string
		want    configstore.OverrideOffer
	}{
		{"a harness row offers none", "CLAUDE.md", "claude", configstore.OverrideOffer{Kind: "none"}},
		{"a harness row inside a skill offers none", "skills/mine/SKILL.md", "pi", configstore.OverrideOffer{Kind: "none"}},
		{"a shared file", "AGENTS.md", "shared", configstore.OverrideOffer{Kind: "available", Unit: "file", Path: "AGENTS.md"}},
		{"a shared nested file outside skills", "commands/review.md", "shared", configstore.OverrideOffer{Kind: "available", Unit: "file", Path: "commands/review.md"}},
		{"a file directly under skills", "skills/README.md", "shared", configstore.OverrideOffer{Kind: "available", Unit: "file", Path: "skills/README.md"}},
		{"a file of a hand-written skill", "skills/mine/docs/a.md", "shared", configstore.OverrideOffer{
			Kind: "elsewhere", Unit: "skill", Path: "skills/mine",
			Reason: "A skill is overridden whole, never file by file, so this file has no override of its own. " +
				"Override skills/mine on its own row to copy the whole skill into a Harness section.",
		}},
		{"a file of a deploy-owned skill", "skills/customcode-notebook/SKILL.md", "shared", configstore.OverrideOffer{
			Kind: "refused", Path: "skills/customcode-notebook", Reason: notebookSkillShadowReason,
		}},
		{"a file of an imported skill", "skills/tdd/SKILL.md", "shared", configstore.OverrideOffer{
			Kind: "refused", Path: "skills/tdd", Reason: importedTddShadowReason,
		}},
		{"a shared row at a deploy-owned path", "CUSTOMCODE.md", "shared", configstore.OverrideOffer{
			Kind: "refused", Path: "CUSTOMCODE.md", Reason: customcodeShadowReason,
		}},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			got, err := fixture.config.OfferOverride(context.Background(), each.path, each.section)
			if err != nil {
				t.Fatalf("OfferOverride: %v", err)
			}
			if got != each.want {
				t.Fatalf("OfferOverride(%s, %s):\n got  %+v\n want %+v", each.path, each.section, got, each.want)
			}
		})
	}
}

func TestSectionLabels(t *testing.T) {
	cases := map[string]string{
		"shared":      "Shared",
		"claude":      "Claude Code only",
		"pi":          "Pi only",
		"opencode":    "opencode only",
		"codex":       "Codex only",
		"antigravity": "Antigravity only",
	}
	for section, want := range cases {
		if got := configstore.SectionLabel(section); got != want {
			t.Errorf("SectionLabel(%s) = %q, want %q", section, got, want)
		}
	}
}
