package rucksack_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const (
	noSuchFile      = "No such file in the Config Dir."
	noSuchDirectory = "No such directory in the Config Dir."
	notebookReason  = "The customcode-notebook skill is customcode's own code. It ships with the " +
		"server and is rewritten when the server starts, so an edit here would be overwritten on the next start."
	shadowOfShippedFile = " is customcode's own file, deploy-owned in the Shared section. No other section " +
		"may hold that path: it would override customcode's copy for one Harness, and no release could correct what it says."
	importedReason = "skills/imported was imported from octo/skills. An imported skill belongs to its source " +
		"and is mirrored from upstream on every Update, so it is read-only here. To change one, fork it " +
		"upstream and import your fork."
	notebookSkillFile = "skills/customcode-notebook/SKILL.md"
)

func TestACreatedFileIsAnsweredAndReadBack(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.sendFitting(http.StatusCreated, "POST", filePath, filePath,
		`{"path":"  notes/today.md ","section":"pi","text":"héllo"}`)
	want := `{"path":"notes/today.md","section":"pi","size_bytes":6,"text":"héllo","read_only":false,"read_only_reason":null}` + "\n"
	if created.Body != want {
		t.Errorf("created = %s, want %s", created.Body, want)
	}
	read := rucksack.sendFitting(http.StatusOK, "GET", filePath, fileAt(filePath, "pi", "notes/today.md"), "")
	if read.Body != want {
		t.Errorf("read = %s, want %s", read.Body, want)
	}
}

func TestAFileCreatedWithoutTextIsEmpty(t *testing.T) {
	rucksack := loggedIn(t)
	created := rucksack.sendFitting(http.StatusCreated, "POST", filePath, filePath, `{"path":"empty.md","section":"shared"}`)
	want := `{"path":"empty.md","section":"shared","size_bytes":0,"text":"","read_only":false,"read_only_reason":null}` + "\n"
	if created.Body != want {
		t.Errorf("created = %s, want %s", created.Body, want)
	}
}

func TestASavedFileHoldsTheNewText(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.create("shared", "notes.md", "before")
	saved := rucksack.sendFitting(http.StatusOK, "PUT", filePath, fileAt(filePath, "shared", "notes.md"), `{"text":"after"}`)
	want := `{"path":"notes.md","section":"shared","size_bytes":5,"text":"after","read_only":false,"read_only_reason":null}` + "\n"
	if saved.Body != want {
		t.Errorf("saved = %s, want %s", saved.Body, want)
	}
	if read := rucksack.send("GET", fileAt(filePath, "shared", "notes.md"), ""); read.Body != want {
		t.Errorf("read = %s, want %s", read.Body, want)
	}
}

func TestAReadOnlyFileIsReadWithItsReason(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	read := rucksack.sendFitting(http.StatusOK, "GET", filePath, fileAt(filePath, "shared", notebookSkillFile), "")
	var file struct {
		ReadOnly       bool   `json:"read_only"`
		ReadOnlyReason string `json:"read_only_reason"`
	}
	if err := json.Unmarshal([]byte(read.Body), &file); err != nil {
		t.Fatal(err)
	}
	if !file.ReadOnly || file.ReadOnlyReason != notebookReason {
		t.Errorf("read_only = %v, reason = %q", file.ReadOnly, file.ReadOnlyReason)
	}
}

func TestReadingAFileRefusals(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.create("shared", "notes.md", "text")
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "GET", fileAt(filePath, "shared", "absent.md"), "")
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "GET", fileAt(filePath, "pi", "notes.md"), "")
	rucksack.assertInvalidInput("GET", fileAt(filePath, "gemini", "notes.md"), "", "section")
	rucksack.assertInvalidInput("GET", filePath+"?section=shared", "", "path")
	rucksack.assertInvalidInput("GET", filePath+"?path=notes.md", "", "section")
}

func TestSavingAFileRefusals(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.withImportedSkill("octo/skills", "shared", "skills/imported/SKILL.md")
	rucksack.create("shared", "notes.md", "text")

	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "PUT", fileAt(filePath, "shared", "absent.md"), `{"text":"x"}`)
	rucksack.assertRefused(http.StatusForbidden, notebookReason, "PUT", fileAt(filePath, "shared", notebookSkillFile), `{"text":"x"}`)
	rucksack.assertRefused(http.StatusForbidden, importedReason, "PUT", fileAt(filePath, "shared", "skills/imported/SKILL.md"), `{"text":"x"}`)
	rucksack.assertInvalidInput("PUT", fileAt(filePath, "shared", "notes.md"), `{}`, "text")
	rucksack.assertInvalidInput("PUT", fileAt(filePath, "shared", "notes.md"), `{"text":7}`, "text")
	rucksack.assertInvalidInput("PUT", fileAt(filePath, "gemini", "notes.md"), `{"text":"x"}`, "section")
	rucksack.assertRefused(http.StatusBadRequest, "Cannot parse request body", "PUT", fileAt(filePath, "shared", "notes.md"), `{"text":`)

	if read := rucksack.send("GET", fileAt(filePath, "shared", "notes.md"), ""); !strings.Contains(read.Body, `"text":"text"`) {
		t.Errorf("a refused save changed the file: %s", read.Body)
	}
}

func TestTheSettingsGuardRefusesASaveAndACreate(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()

	saved := rucksack.send("PUT", fileAt(filePath, "claude", "settings.json"), `{"text":"{not json"}`)
	if saved.Status != http.StatusUnprocessableEntity || !strings.Contains(saved.Body, "settings.json") {
		t.Errorf("save of a broken settings.json: %d %s, want a 422 naming the file", saved.Status, saved.Body)
	}
	kept := rucksack.send("GET", fileAt(filePath, "claude", "settings.json"), "")
	if !strings.Contains(kept.Body, "statusLine") {
		t.Errorf("the refused save changed settings.json: %s", kept.Body)
	}
	created := rucksack.send("POST", filePath, `{"path":"settings.json","section":"pi","text":"[1, 2]"}`)
	if created.Status != http.StatusUnprocessableEntity {
		t.Errorf("create of a settings.json that is no object: %d %s, want 422", created.Status, created.Body)
	}
}

func TestCreatingAFileRefusals(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.create("shared", "notes.md", "text")
	rucksack.create("shared", "docs/guide.md", "text")
	post := func(path, section string) string {
		return jsonBody(t, map[string]string{"path": path, "section": section, "text": "x"})
	}

	rucksack.assertRefused(http.StatusConflict, "notes.md already exists in the Config Dir.", "POST", filePath, post("notes.md", "shared"))
	rucksack.assertRefused(http.StatusConflict,
		"docs is a directory in the Config Dir (Shared), so no file can be stored under that name.", "POST", filePath, post("docs", "pi"))
	rucksack.assertRefused(http.StatusConflict,
		"notes.md is a file in the Config Dir (Shared), so nothing can be stored inside it.", "POST", filePath, post("notes.md/inner.md", "codex"))
	rucksack.assertRefused(http.StatusForbidden, "skills/customcode-notebook/extra.md"+shadowOfShippedFile,
		"POST", filePath, post("skills/customcode-notebook/extra.md", "pi"))
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'../up.md' is not a path the Config Dir can hold: path contains an empty, '.' or '..' segment. "+
			"Paths are relative to the Config Dir's root and separated by '/'.", "POST", filePath, post("../up.md", "shared"))
	rucksack.assertRefused(http.StatusUnprocessableEntity,
		"'' is not a path the Config Dir can hold: path is empty. "+
			"Paths are relative to the Config Dir's root and separated by '/'.", "POST", filePath, post("   ", "shared"))

	excluded := rucksack.send("POST", filePath, post(".credentials.json", "claude"))
	if excluded.Status != http.StatusUnprocessableEntity || !strings.Contains(excluded.Body, "names content the Config Dir never carries") {
		t.Errorf("create of a Machine-local file: %d %s", excluded.Status, excluded.Body)
	}
	badSkill := rucksack.send("POST", filePath, post("skills/My_Skill/SKILL.md", "shared"))
	if badSkill.Status != http.StatusUnprocessableEntity || !strings.Contains(badSkill.Body, "'My_Skill' cannot be a skill") {
		t.Errorf("create under a bad skill name: %d %s", badSkill.Status, badSkill.Body)
	}

	rucksack.assertInvalidInput("POST", filePath, `{"section":"shared"}`, "path")
	rucksack.assertInvalidInput("POST", filePath, `{"path":"","section":"shared"}`, "path")
	rucksack.assertInvalidInput("POST", filePath, post(strings.Repeat("a", 501), "shared"), "path")
	rucksack.assertInvalidInput("POST", filePath, `{"path":"a.md"}`, "section")
	rucksack.assertInvalidInput("POST", filePath, post("a.md", "gemini"), "section")
	rucksack.assertInvalidInput("POST", filePath, `{"path":"a.md","section":"shared","text":null}`, "text")
	rucksack.assertInvalidInput("POST", filePath, `[]`, "payload")
}

func TestDeletingAFile(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.create("shared", "notes.md", "text")

	rucksack.sendFitting(http.StatusNoContent, "DELETE", filePath, fileAt(filePath, "shared", "notes.md"), "")
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "GET", fileAt(filePath, "shared", "notes.md"), "")
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "DELETE", fileAt(filePath, "shared", "notes.md"), "")
	rucksack.assertRefused(http.StatusForbidden, notebookReason, "DELETE", fileAt(filePath, "shared", notebookSkillFile), "")
	rucksack.assertInvalidInput("DELETE", fileAt(filePath, "gemini", "notes.md"), "", "section")
	rucksack.assertInvalidInput("DELETE", filePath+"?section=shared", "", "path")
}

func TestDeletingADirectory(t *testing.T) {
	rucksack := loggedIn(t)
	rucksack.withShippedFiles()
	rucksack.create("shared", "docs/a.md", "a")
	rucksack.create("shared", "docs/deep/b.md", "b")
	rucksack.create("shared", "docs-other.md", "kept")
	rucksack.create("pi", "docs/a.md", "kept")

	rucksack.sendFitting(http.StatusNoContent, "DELETE", directoryPath, fileAt(directoryPath, "shared", "docs"), "")
	rucksack.assertRefused(http.StatusNotFound, noSuchFile, "GET", fileAt(filePath, "shared", "docs/deep/b.md"), "")
	for _, kept := range [][2]string{{"shared", "docs-other.md"}, {"pi", "docs/a.md"}} {
		if read := rucksack.send("GET", fileAt(filePath, kept[0], kept[1]), ""); read.Status != http.StatusOK {
			t.Errorf("%s %s was deleted with the directory: %d", kept[0], kept[1], read.Status)
		}
	}
	rucksack.assertRefused(http.StatusNotFound, noSuchDirectory, "DELETE", fileAt(directoryPath, "shared", "docs"), "")
	rucksack.assertRefused(http.StatusForbidden, notebookSkillFile+" cannot be deleted: "+notebookReason,
		"DELETE", fileAt(directoryPath, "shared", "skills/customcode-notebook"), "")
	rucksack.assertInvalidInput("DELETE", fileAt(directoryPath, "gemini", "docs"), "", "section")
}

func TestEveryAcceptedWriteAndNoRefusedOneRunsTheChangeHookOfTheSharedStore(t *testing.T) {
	rucksack := loggedIn(t)
	changes := 0
	rucksack.server.Config.OnChange(func(context.Context) { changes++ })

	rucksack.create("shared", "notes.md", "text")
	rucksack.send("PUT", fileAt(filePath, "shared", "notes.md"), `{"text":"again"}`)
	rucksack.send("POST", overridePath, `{"path":"notes.md","section":"pi","unit":"file"}`)
	rucksack.send("DELETE", fileAt(filePath, "pi", "notes.md"), "")
	if changes != 4 {
		t.Fatalf("change hook ran %d times after four accepted writes, want 4", changes)
	}
	rucksack.send("POST", filePath, `{"path":"notes.md","section":"shared"}`)
	rucksack.send("DELETE", fileAt(filePath, "pi", "notes.md"), "")
	if changes != 4 {
		t.Fatalf("change hook ran %d times, want it untouched by two refused writes", changes)
	}
}

func TestEveryConfigDirRouteNeedsASession(t *testing.T) {
	rucksack := loggedIn(t)
	for _, call := range [][2]string{
		{"GET", fileAt(filePath, "shared", "notes.md")},
		{"PUT", fileAt(filePath, "shared", "notes.md")},
		{"POST", filePath},
		{"DELETE", fileAt(filePath, "shared", "notes.md")},
		{"DELETE", fileAt(directoryPath, "shared", "docs")},
		{"POST", overridePath},
	} {
		if answer := rucksack.server.Send(call[0], call[1], `{}`); answer.Status != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: %d, want 401", call[0], call[1], answer.Status)
		}
	}
}
