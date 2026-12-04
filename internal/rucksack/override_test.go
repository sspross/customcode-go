package rucksack_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestOverridingASharedFileCopiesItIntoTheHarnessSection(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.create("shared", "notes.md", "shared text")

	overridden := rucksack.sendFitting(http.StatusCreated, "POST", overridePath, overridePath,
		`{"path":"notes.md","section":"pi","unit":"file"}`)
	if want := `{"path":"notes.md","section":"pi"}` + "\n"; overridden.Body != want {
		t.Errorf("override = %s, want %s", overridden.Body, want)
	}
	copied := rucksack.send("GET", fileAt(filePath, "pi", "notes.md"), "")
	if !strings.Contains(copied.Body, `"text":"shared text"`) {
		t.Errorf("the copy = %s", copied.Body)
	}
}

func TestOverridingASkillCopiesItWholeAndOpensItsSkillFile(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.create("shared", "skills/mine/SKILL.md", "skill")
	rucksack.create("shared", "skills/mine/extra.md", "extra")

	overridden := rucksack.sendFitting(http.StatusCreated, "POST", overridePath, overridePath,
		`{"path":"skills/mine","section":"codex","unit":"skill"}`)
	if want := `{"path":"skills/mine/SKILL.md","section":"codex"}` + "\n"; overridden.Body != want {
		t.Errorf("override = %s, want %s", overridden.Body, want)
	}
	copied := rucksack.send("GET", fileAt(filePath, "codex", "skills/mine/extra.md"), "")
	if !strings.Contains(copied.Body, `"text":"extra"`) {
		t.Errorf("the second file of the skill = %d %s", copied.Status, copied.Body)
	}
}

func TestOverrideRefusals(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.create("shared", "notes.md", "text")
	rucksack.create("shared", "skills/mine/SKILL.md", "skill")
	rucksack.create("pi", "notes.md", "pi already")

	rucksack.assertRefused(http.StatusForbidden, notebookSkillFile+shadowOfShippedFile, "POST", overridePath,
		`{"path":"skills/customcode-notebook","section":"pi","unit":"skill"}`)
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "POST", overridePath,
		`{"path":"absent.md","section":"pi","unit":"file"}`)
	rucksack.assertRefused(http.StatusNotFound, noSuchDirectory, "POST", overridePath,
		`{"path":"skills/absent","section":"pi","unit":"skill"}`)
	rucksack.assertRefused(http.StatusConflict, "notes.md already exists in the Config Dir.", "POST", overridePath,
		`{"path":"notes.md","section":"pi","unit":"file"}`)
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"skills/mine/SKILL.md is part of skills/mine, and a skill is overridden whole, never file by file: "+
			"a Harness's skill directory replaces the shared skill of that name entirely, so copying this one "+
			"file would leave the Harness holding a skill with the rest of its files missing. Override skills/mine instead.",
		"POST", overridePath, `{"path":"skills/mine/SKILL.md","section":"pi","unit":"file"}`)

	rucksack.assertInvalidInput("POST", overridePath, `{"path":"notes.md","section":"codex","unit":"folder"}`, "unit")
	rucksack.assertInvalidInput("POST", overridePath, `{"path":"notes.md","section":"codex"}`, "unit")
	rucksack.assertInvalidInput("POST", overridePath, `{"path":"notes.md","section":"gemini","unit":"file"}`, "section")
	rucksack.assertInvalidInput("POST", overridePath, `{"section":"codex","unit":"file"}`, "path")

	if read := rucksack.send("GET", fileAt(filePath, "codex", "notes.md"), ""); read.Status != http.StatusNotFound {
		t.Errorf("a refused override left a row: %d %s", read.Status, read.Body)
	}
}
