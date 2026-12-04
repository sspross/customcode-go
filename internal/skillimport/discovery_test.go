package skillimport_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/skillimport"
	"github.com/sspross/customcode-go/internal/skillimport/skilltest"
)

func skillFile(frontmatter string) string {
	return "---\n" + frontmatter + "\n---\n\n# Body\n"
}

func offeredPlaces(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	places := map[string]string{}
	for _, skill := range fetchedFiles(t, files).OfferedSkills() {
		if earlier, twice := places[skill.Name]; twice {
			places[skill.Name] = earlier + " + " + skill.Path
			continue
		}
		places[skill.Name] = skill.Path
	}
	return places
}

func TestTheFixtureRepositoryOffersExactlyItsPublishedSkills(t *testing.T) {
	offered := fetchedFiles(t, skilltest.RepoFiles()).OfferedSkills()

	want := []skillimport.OfferedSkill{
		{Name: "Data_Science", Path: "skills/engineering/Data_Science", Description: "A skill whose directory name could never be a slash command."},
		{Name: "grilling", Path: "skills/productivity/deep/grilling", Description: "Grill a plan until it holds."},
		{Name: "octo-toolkit", Path: "", Description: "The repository's own skill, sitting at the repository root."},
		{Name: "planning", Path: ".agents/skills/planning", Description: "Plan the change before writing a line of it."},
		{Name: "research", Path: "skills/engineering/research", Description: "Investigate a question against primary sources."},
		{Name: "reviewing", Path: "skills/.curated/reviewing", Description: "Review a change against the standards it claims to meet."},
		{Name: "shipping", Path: "plugins/release/skills/shipping", Description: "Ship a release the way this repository ships releases."},
		{Name: "tdd", Path: "skills/engineering/tdd", Description: "Test-driven development: red, green, refactor."},
		{Name: "tdd-course", Path: "skills/engineering/tdd-course", Description: "The long-form TDD course, not the working loop."},
	}
	if !reflect.DeepEqual(offered, want) {
		t.Fatalf("offered:\n got  %+v\n want %+v", offered, want)
	}
}

func TestASkillAtTheRepositoryRootIsNamedByItsFrontmatterElseByTheRepository(t *testing.T) {
	named := offeredPlaces(t, map[string]string{"SKILL.md": skillFile("name: \"toolkit\"")})
	if _, offered := named["toolkit"]; !offered || len(named) != 1 {
		t.Fatalf("offered = %v, want toolkit", named)
	}
	unnamed := offeredPlaces(t, map[string]string{"SKILL.md": "# No frontmatter\n"})
	if _, offered := unnamed["skills"]; !offered || len(unnamed) != 1 {
		t.Fatalf("offered = %v, want the repository name", unnamed)
	}
}

func TestANestedSkillIsOfferedUpToItsDepthBound(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"top/SKILL.md":                          "x",
		"top-two/deep/SKILL.md":                 "x",
		"skills/a/SKILL.md":                     "x",
		"skills/one/two/three/SKILL.md":         "x",
		"skills/one/two/three/four/SKILL.md":    "x",
		".claude/skills/one/two/c/SKILL.md":     "x",
		".claude/skills/one/two/c/d/SKILL.md":   "x",
		"skills/.experimental/e/SKILL.md":       "x",
		"skills/.system/s/SKILL.md":             "x",
		"skills/.curated/1/2/3/4/SKILL.md":      "x",
		"unknown-root/skills/missed/SKILL.md":   "x",
		".pi/skills/pi-skill/SKILL.md":          "x",
		".zencoder/skills/last-listed/SKILL.md": "x",
	})
	want := map[string]string{
		"top":         "top",
		"a":           "skills/a",
		"three":       "skills/one/two/three",
		"c":           ".claude/skills/one/two/c",
		"e":           "skills/.experimental/e",
		"s":           "skills/.system/s",
		"pi-skill":    ".pi/skills/pi-skill",
		"last-listed": ".zencoder/skills/last-listed",
	}
	if !reflect.DeepEqual(places, want) {
		t.Fatalf("offered:\n got  %v\n want %v", places, want)
	}
}

func TestASkillInsideASkillIsShadowedByItsHolder(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"skills/outer/SKILL.md":                 "x",
		"skills/outer/inner/SKILL.md":           "x",
		"skills/outer/examples/deep/SKILL.md":   "x",
		".agents/skills/kit/SKILL.md":           "x",
		".agents/skills/kit/templates/SKILL.md": "x",
	})
	want := map[string]string{"outer": "skills/outer", "kit": ".agents/skills/kit"}
	if !reflect.DeepEqual(places, want) {
		t.Fatalf("offered:\n got  %v\n want %v", places, want)
	}
}

func TestARootSkillDoesNotShadowTheCatalogBelowIt(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"SKILL.md":            skillFile("name: toolkit"),
		"skills/tdd/SKILL.md": "x",
		"direct/SKILL.md":     "x",
	})
	want := map[string]string{"toolkit": "", "tdd": "skills/tdd", "direct": "direct"}
	if !reflect.DeepEqual(places, want) {
		t.Fatalf("offered:\n got  %v\n want %v", places, want)
	}
}

func TestBuildAndDependencyDirectoriesAreNeverWalked(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"skills/node_modules/dep/SKILL.md": "x",
		"skills/a/dist/SKILL.md":           "x",
		"skills/build/b/SKILL.md":          "x",
		"skills/.git/g/SKILL.md":           "x",
		"skills/kept/SKILL.md":             "x",
	})
	if want := map[string]string{"kept": "skills/kept"}; !reflect.DeepEqual(places, want) {
		t.Fatalf("offered = %v, want %v", places, want)
	}
}

func TestTwoSkillsOfOneNameAreBothOffered(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"skills/a/tdd/SKILL.md": "x",
		"skills/b/tdd/SKILL.md": "x",
	})
	if want := map[string]string{"tdd": "skills/a/tdd + skills/b/tdd"}; !reflect.DeepEqual(places, want) {
		t.Fatalf("offered = %v, want %v", places, want)
	}
}

func TestPluginManifestsDeclareSkillsOutsideEveryRoot(t *testing.T) {
	holders := map[string]string{
		"plugins/release/skills/shipping/SKILL.md": "x",
		"plugins/release/tools/packing/SKILL.md":   "x",
		"vendor/plugins/alpha/skills/one/SKILL.md": "x",
		"vendor/plugins/beta/two/SKILL.md":         "x",
		"vendor/plugins/three/SKILL.md":            "x",
		"vendor/four/SKILL.md":                     "x",
		"elsewhere/undeclared/SKILL.md":            "x",
	}
	holders[".claude-plugin/plugin.json"] = `{"skills": ["./plugins/release/skills/shipping",
		"./plugins/release/skills/../tools/./packing", "plugins/no-relative-prefix", "./declared/but/absent",
		"./../outside", 7]}`
	holders[".claude-plugin/marketplace.json"] = `{
		"metadata": {"pluginRoot": "./vendor/plugins"},
		"plugins": [
			{"name": "alpha", "source": "./alpha", "skills": ["./skills/one"]},
			{"name": "beta", "source": "beta", "skills": ["./two"]},
			{"name": "rootless", "skills": ["./three"]},
			{"name": "up", "source": "./..", "skills": ["./four"]},
			{"name": "remote", "source": {"source": "github", "repo": "octo/remote"}, "skills": ["./elsewhere/undeclared"]},
			"not an object"
		]}`

	places := offeredPlaces(t, holders)

	want := map[string]string{
		"shipping": "plugins/release/skills/shipping",
		"packing":  "plugins/release/tools/packing",
		"one":      "vendor/plugins/alpha/skills/one",
		"two":      "vendor/plugins/beta/two",
		"three":    "vendor/plugins/three",
		"four":     "vendor/four",
	}
	if !reflect.DeepEqual(places, want) {
		t.Fatalf("offered:\n got  %v\n want %v", places, want)
	}
}

func TestAManifestThatDoesNotParseDeclaresNothing(t *testing.T) {
	for _, manifest := range []string{"{not json", `["a list"]`, `{"skills": "./plugins/x"}`, `{"skills": {"a": 1}}`} {
		places := offeredPlaces(t, map[string]string{
			"plugins/x/SKILL.md":              "x",
			"skills/kept/SKILL.md":            "x",
			".claude-plugin/plugin.json":      manifest,
			".claude-plugin/marketplace.json": manifest,
		})
		if want := map[string]string{"kept": "skills/kept"}; !reflect.DeepEqual(places, want) {
			t.Errorf("manifest %s: offered = %v, want %v", manifest, places, want)
		}
	}
}

func TestAMarketplaceWithAnUnusablePluginRootDeclaresNothing(t *testing.T) {
	places := offeredPlaces(t, map[string]string{
		"plugins/x/SKILL.md": "x",
		".claude-plugin/marketplace.json": `{"metadata": {"pluginRoot": "plugins"},
			"plugins": [{"skills": ["./plugins/x", "./x"]}]}`,
	})
	if len(places) != 0 {
		t.Fatalf("offered = %v, want nothing", places)
	}
}

func TestASkillMarkedInternalIsNotOffered(t *testing.T) {
	for label, frontmatter := range map[string]string{
		"nested":          "name: a\nmetadata:\n  internal: true",
		"nested deeper":   "metadata:\n  author: octo\n\n  internal:   true\nname: a",
		"inline":          "metadata: {internal: true}",
		"windows endings": "name: a\r\nmetadata:\r\n  internal: true",
	} {
		places := offeredPlaces(t, map[string]string{"skills/a/SKILL.md": skillFile(frontmatter)})
		if len(places) != 0 {
			t.Errorf("%s: offered = %v, want nothing", label, places)
		}
	}
	for label, frontmatter := range map[string]string{
		"false":                  "metadata:\n  internal: false",
		"outside metadata":       "internal: true",
		"after the metadata key": "metadata:\n  author: octo\nother:\n  internal: true",
		"another word":           "metadata:\n  notinternal: true\n  internal: trueish",
		"in the body":            "name: a\n---\nmetadata:\n  internal: true",
	} {
		places := offeredPlaces(t, map[string]string{"skills/a/SKILL.md": skillFile(frontmatter)})
		if len(places) != 1 {
			t.Errorf("%s: offered = %v, want the skill", label, places)
		}
	}
}

func TestTheDescriptionIsTheUnquotedFrontmatterValueCutAtThreeHundredCharacters(t *testing.T) {
	descriptionOf := func(file string) string {
		offered := fetchedFiles(t, map[string]string{"skills/a/SKILL.md": file}).OfferedSkills()
		if len(offered) != 1 {
			t.Fatalf("offered = %+v", offered)
		}
		return offered[0].Description
	}
	for file, want := range map[string]string{
		skillFile("description: plain: with a colon"):             "plain: with a colon",
		skillFile("description:   \"quoted\"  "):                  "quoted",
		skillFile("description: 'single'"):                        "single",
		skillFile("nested:\n  description: indented\nname: a"):    "",
		skillFile("description: " + strings.Repeat("é", 301)):     strings.Repeat("é", 300),
		"description: no frontmatter fence\n":                     "",
		"---\ndescription: unterminated frontmatter still counts": "unterminated frontmatter still counts",
	} {
		if got := descriptionOf(file); got != want {
			t.Errorf("file %q: description = %q, want %q", file, got, want)
		}
	}
}
