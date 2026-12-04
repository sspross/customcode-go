package configstore_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/store"
)

type fixture struct {
	config  *configstore.Store
	db      *sql.DB
	changes int
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	opened, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	created := &fixture{config: configstore.New(opened), db: opened.DB()}
	created.config.OnChange(func(context.Context) { created.changes++ })
	return created
}

func (f *fixture) create(t *testing.T, section, path, text string) {
	t.Helper()
	if err := f.config.Create(context.Background(), path, text, section); err != nil {
		t.Fatalf("Create(%s, %s): %v", section, path, err)
	}
}

func (f *fixture) insertUnchecked(t *testing.T, section, path, text string) {
	t.Helper()
	if _, err := f.db.ExecContext(context.Background(),
		"INSERT INTO config_file (section, path, content) VALUES (?, ?, ?)", section, path, text); err != nil {
		t.Fatalf("insert %s %s: %v", section, path, err)
	}
}

func (f *fixture) importSkillFiles(t *testing.T, ownerRepo, section string, paths ...string) {
	t.Helper()
	result, err := f.db.ExecContext(context.Background(),
		"INSERT INTO skill_source (owner_repo, tracked_ref, imported_at) VALUES (?, 'main', '2026-12-04 12:00:00.000000')",
		ownerRepo)
	if err != nil {
		t.Fatalf("insert skill source %s: %v", ownerRepo, err)
	}
	sourceID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("skill source id: %v", err)
	}
	for _, path := range paths {
		if _, err := f.db.ExecContext(context.Background(),
			"INSERT INTO config_file (section, path, content, source_id) VALUES (?, ?, 'imported', ?)",
			section, path, sourceID); err != nil {
			t.Fatalf("insert imported %s: %v", path, err)
		}
	}
}

func (f *fixture) stored(t *testing.T) []string {
	t.Helper()
	files, err := f.config.Files(context.Background())
	if err != nil {
		t.Fatalf("Files: %v", err)
	}
	lines := []string{}
	for _, file := range files {
		lines = append(lines, file.Section+" "+file.Path+" = "+file.Content)
	}
	return lines
}

func (f *fixture) assertStored(t *testing.T, want ...string) {
	t.Helper()
	if got := f.stored(t); !slices.Equal(got, want) {
		t.Fatalf("stored rows:\n got  %q\n want %q", got, want)
	}
}

func (f *fixture) assertChanges(t *testing.T, want int) {
	t.Helper()
	if f.changes != want {
		t.Fatalf("store-changed hook ran %d times, want %d", f.changes, want)
	}
}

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

const (
	notebookReason = "The customcode-notebook skill is customcode's own code. It ships with the server and is " +
		"rewritten when the server starts, so an edit here would be overwritten on the next start."
	parcelReason = "The customcode-parcel skill is customcode's own code. It teaches the Agent the parcel wire " +
		"contract, ships with the server and is rewritten when the server starts, so an edit here would be " +
		"overwritten on the next start."
	claudeReason = "CUSTOMCODE.md is what customcode itself tells the Agent about this environment. It ships " +
		"with the server and is rewritten when the server starts, so an edit here would be overwritten on the " +
		"next start. The file that reaches it is yours: drop the @CUSTOMCODE.md line from CLAUDE.md to switch " +
		"these instructions off."
	piReason = "APPEND_SYSTEM.md is what customcode itself tells a Pi agent about this environment. It ships " +
		"with the server and is rewritten when the server starts, so an edit here would be overwritten on the " +
		"next start. Pi has no import line to drop, so unlike Claude Code's CUSTOMCODE.md these instructions " +
		"cannot be switched off; AGENTS.md beside it is wholly yours."
	opencodeReason = "CUSTOMCODE.md is what customcode itself tells an opencode agent about this environment. " +
		"It ships with the server and is rewritten when the server starts, so an edit here would be overwritten " +
		"on the next start. The pointer to it is yours: delete the instructions entry in opencode.json to switch " +
		"these instructions off."
	codexReason = "CUSTOMCODE.md is what customcode itself tells a Codex agent about this environment. It ships " +
		"with the server and is rewritten when the server starts, so an edit here would be overwritten on the " +
		"next start. The pointer to it is yours: drop the line naming it from AGENTS.md to switch these " +
		"instructions off. Codex has no import syntax, so that line asks the agent to read this file rather " +
		"than pulling it in."
	antigravityReason = "rules/customcode.md is what customcode itself tells an Antigravity agent about this " +
		"environment. It ships with the server and is rewritten when the server starts, so an edit here would be " +
		"overwritten on the next start. Antigravity loads every always-on rule in this folder by itself, so " +
		"there is no pointer to drop and these instructions cannot be switched off; AGENTS.md is wholly yours."

	customcodeShadowReason = "CUSTOMCODE.md is customcode's own file, deploy-owned in the Claude Code only, " +
		"opencode only and Codex only sections. No other section may hold that path: it would override " +
		"customcode's copy for one Harness, and no release could correct what it says."
	notebookFileShadowReason = "skills/customcode-notebook/SKILL.md is customcode's own file, deploy-owned in " +
		"the Shared section. No other section may hold that path: it would override customcode's copy for one " +
		"Harness, and no release could correct what it says."
	notebookSkillShadowReason = "skills/customcode-notebook is customcode's own code, deploy-owned in the " +
		"Shared section. No other section may hold a copy of it: the copy would replace what customcode says " +
		"about itself for one Harness, and no release could correct it."
	importedTddReason = "skills/tdd was imported from example/skills. An imported skill belongs to its source " +
		"and is mirrored from upstream on every Update, so it is read-only here. To change one, fork it " +
		"upstream and import your fork."
	importedTddShadowReason = "skills/tdd was imported from example/skills into the Shared section. No other " +
		"section may hold a file under it: it would override the imported skill for one Harness, and an " +
		"imported skill is read-only with no escape hatch. To change one, fork it upstream and import your fork."
)
