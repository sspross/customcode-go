package rucksack_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestTheListingNeedsASession(t *testing.T) {
	rucksack := loggedIn(t)
	if answer := rucksack.server.Get(rucksackPath); answer.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", answer.Status)
	}
}

func TestAnEmptyStoreListsNoFilesAndEveryHarness(t *testing.T) {
	rucksack := loggedIn(t)
	answer := rucksack.sendFitting(http.StatusOK, "GET", rucksackPath, rucksackPath, "")
	for _, emptyList := range []string{`"files":[]`, `"env":[]`, `"skill_sources":[]`, `"claude":[]`, `"antigravity":[]`} {
		if !strings.Contains(answer.Body, emptyList) {
			t.Errorf("listing %s lacks %s", answer.Body, emptyList)
		}
	}
	listed := rucksack.listing()
	wantTargets := map[string]string{
		"claude":      "~/.customcode/claude",
		"pi":          "~/.customcode/pi",
		"opencode":    "~/.customcode/opencode",
		"codex":       "~/.customcode/codex",
		"antigravity": "~/.customcode/antigravity",
	}
	if !reflect.DeepEqual(listed.ConfigDir.HarnessTargets, wantTargets) {
		t.Errorf("harness_targets = %v, want %v", listed.ConfigDir.HarnessTargets, wantTargets)
	}
}

func TestTheListingNamesTheMachineLocalPathsTheCreateFormRefuses(t *testing.T) {
	listed := loggedIn(t).listing()
	local := listed.ConfigDir.MachineLocal
	for list, want := range map[string]string{
		"filenames":          ".credentials.json",
		"root_filenames":     "config.json",
		"filename_suffixes":  ".sqlite",
		"directory_prefixes": "sessions/",
	} {
		found := false
		for _, name := range local[list] {
			found = found || name == want
		}
		if !found {
			t.Errorf("machine_local.%s = %v, want it to hold %s", list, local[list], want)
		}
	}
}

func TestEveryRowCarriesItsSizeItsVerdictAndItsOverrideOffer(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.create("shared", "notes.md", "héllo")
	rucksack.create("shared", "skills/mine/SKILL.md", "mine")
	rucksack.create("pi", "pi-only.md", "pi")
	rucksack.withImportedSkill("octo/skills", "shared", "skills/imported/SKILL.md")

	type row struct {
		sizeBytes      int
		readOnly       bool
		readOnlyReason string
		deployOwned    bool
		kind           string
		unit           string
		path           string
		reason         string
	}
	got := map[string]row{}
	for _, file := range rucksack.listing().ConfigDir.Files {
		got[file.Section+":"+file.Path] = row{
			sizeBytes: file.SizeBytes, readOnly: file.ReadOnly, readOnlyReason: text(file.ReadOnlyReason),
			deployOwned: file.DeployOwned, kind: file.Override.Kind, unit: text(file.Override.Unit),
			path: text(file.Override.Path), reason: text(file.Override.Reason),
		}
	}

	if want := (row{sizeBytes: 6, readOnlyReason: "<null>", kind: "available", unit: "file", path: "notes.md", reason: "<null>"}); got["shared:notes.md"] != want {
		t.Errorf("shared:notes.md = %+v, want %+v", got["shared:notes.md"], want)
	}
	if want := (row{sizeBytes: 2, readOnlyReason: "<null>", kind: "none", unit: "<null>", path: "<null>", reason: "<null>"}); got["pi:pi-only.md"] != want {
		t.Errorf("pi:pi-only.md = %+v, want %+v", got["pi:pi-only.md"], want)
	}
	handWritten := got["shared:skills/mine/SKILL.md"]
	if handWritten.readOnly || handWritten.kind != "elsewhere" || handWritten.unit != "skill" || handWritten.path != "skills/mine" ||
		!strings.HasPrefix(handWritten.reason, "A skill is overridden whole, never file by file") {
		t.Errorf("shared:skills/mine/SKILL.md = %+v", handWritten)
	}
	imported := got["shared:skills/imported/SKILL.md"]
	if !imported.readOnly || imported.deployOwned || imported.kind != "refused" || imported.unit != "<null>" || imported.path != "skills/imported" ||
		!strings.HasPrefix(imported.readOnlyReason, "skills/imported was imported from octo/skills.") ||
		!strings.HasPrefix(imported.reason, "skills/imported was imported from octo/skills into the Shared section.") {
		t.Errorf("shared:skills/imported/SKILL.md = %+v", imported)
	}
	shipped := got["claude:CUSTOMCODE.md"]
	if !shipped.readOnly || !shipped.deployOwned || shipped.kind != "none" ||
		!strings.Contains(shipped.readOnlyReason, "ships with the server and is rewritten when the server starts") {
		t.Errorf("claude:CUSTOMCODE.md = %+v", shipped)
	}
	shippedSkill := got["shared:skills/customcode-notebook/SKILL.md"]
	if !shippedSkill.readOnly || !shippedSkill.deployOwned || shippedSkill.kind != "refused" || shippedSkill.path != "skills/customcode-notebook" {
		t.Errorf("shared:skills/customcode-notebook/SKILL.md = %+v", shippedSkill)
	}
}

func TestTheResolvedListingIsWhatEachHarnessReceives(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.create("shared", "notes.md", "shared")
	rucksack.create("shared", "skills/mine/SKILL.md", "shared skill")
	rucksack.create("shared", "skills/mine/extra.md", "extra")
	rucksack.create("pi", "notes.md", "pi")
	rucksack.create("pi", "skills/mine/SKILL.md", "pi skill")

	resolved := rucksack.listing().ConfigDir.Resolved
	lines := func(harnessKey string) []string {
		found := []string{}
		for _, entry := range resolved[harnessKey] {
			found = append(found, entry.Section+":"+entry.Path)
		}
		return found
	}
	if got, want := lines("pi"), []string{"pi:notes.md", "pi:skills/mine/SKILL.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("resolved.pi = %v, want %v", got, want)
	}
	if got, want := lines("codex"), []string{"shared:notes.md", "shared:skills/mine/SKILL.md", "shared:skills/mine/extra.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("resolved.codex = %v, want %v", got, want)
	}
}
