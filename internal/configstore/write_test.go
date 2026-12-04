package configstore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
)

var background = context.Background()

const refusingGuardSentence = "the guard refuses this content"

func refuseContentNamed(refusedText string) configstore.ContentGuard {
	return func(_, text, _ string) string {
		if text == refusedText {
			return refusingGuardSentence
		}
		return ""
	}
}

func TestSaveReplacesTheContentOfOneSection(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "shared words")
	fixture.create(t, "pi", "AGENTS.md", "pi words")

	err := fixture.config.Save(background, "AGENTS.md", "new pi words", "pi")

	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	fixture.assertStored(t, "pi AGENTS.md = new pi words", "shared AGENTS.md = shared words")
	fixture.assertChanges(t, 3)
}

func TestSaveOfAPathTheSectionDoesNotHoldIsA404AndCreatesNothing(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "shared words")

	missing := fixture.config.Save(background, "AGENTS.md", "x", "pi")
	impossible := fixture.config.Save(background, "../etc/passwd", "x", "shared")

	assertRefused(t, missing, 404, "No such file in the Config Dir.")
	assertRefused(t, impossible, 404, "No such file in the Config Dir.")
	fixture.assertStored(t, "shared AGENTS.md = shared words")
	fixture.assertChanges(t, 1)
}

func TestSaveAsksExistenceBeforeOwnership(t *testing.T) {
	fixture := newFixture(t)

	err := fixture.config.Save(background, "CUSTOMCODE.md", "x", "claude")

	assertRefused(t, err, 404, "No such file in the Config Dir.")
}

func TestSaveOfAReadOnlyRowIsA403WithItsReason(t *testing.T) {
	fixture := newFixture(t)
	fixture.insertUnchecked(t, "claude", "CUSTOMCODE.md", "customcode's words")
	fixture.insertUnchecked(t, "shared", "skills/customcode-notebook/SKILL.md", "notebook")
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	fixture.config.GuardContent(refuseContentNamed("x"))

	assertRefused(t, fixture.config.Save(background, "CUSTOMCODE.md", "x", "claude"), 403, claudeReason)
	assertRefused(t, fixture.config.Save(background, "skills/customcode-notebook/SKILL.md", "x", "shared"), 403, notebookReason)
	assertRefused(t, fixture.config.Save(background, "skills/tdd/SKILL.md", "x", "shared"), 403, importedTddReason)
	fixture.assertStored(t,
		"claude CUSTOMCODE.md = customcode's words",
		"shared skills/customcode-notebook/SKILL.md = notebook",
		"shared skills/tdd/SKILL.md = imported",
	)
	fixture.assertChanges(t, 0)
}

func TestSaveOfContentTheGuardRefusesIsA422AndKeepsTheContent(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "claude", "settings.json", "{}")
	fixture.config.GuardContent(refuseContentNamed("not json"))

	err := fixture.config.Save(background, "settings.json", "not json", "claude")

	assertRefused(t, err, 422, refusingGuardSentence)
	fixture.assertStored(t, "claude settings.json = {}")
	fixture.assertChanges(t, 1)
}

func TestTheGuardIsHandedThePathTheTextAndTheSection(t *testing.T) {
	fixture := newFixture(t)
	var asked []string
	fixture.config.GuardContent(func(path, text, section string) string {
		asked = append(asked, section+" "+path+" = "+text)
		return ""
	})

	fixture.create(t, "claude", "settings.json", "{}")
	if err := fixture.config.Save(background, "settings.json", `{"a":1}`, "claude"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	want := `claude settings.json = {} | claude settings.json = {"a":1}`
	if got := strings.Join(asked, " | "); got != want {
		t.Fatalf("guard was asked %q, want %q", got, want)
	}
}

func TestCreateAddsARow(t *testing.T) {
	fixture := newFixture(t)

	fixture.create(t, "shared", "skills/mine/SKILL.md", "my skill")
	fixture.create(t, "shared", "empty.md", "")
	fixture.create(t, "codex", "notes/ünïcode.md", "grüezi")

	fixture.assertStored(t,
		"shared empty.md = ",
		"codex notes/ünïcode.md = grüezi",
		"shared skills/mine/SKILL.md = my skill",
	)
	fixture.assertChanges(t, 3)
	file, found, err := fixture.config.File(background, "notes/ünïcode.md", "codex")
	if err != nil || !found || file.Content != "grüezi" {
		t.Fatalf("File = %+v, %v, %v", file, found, err)
	}
	if _, found, _ := fixture.config.File(background, "notes/ünïcode.md", "shared"); found {
		t.Fatal("the row is readable in a section that does not hold it")
	}
}

func TestCreateRefusesAPathTheConfigDirCannotHold(t *testing.T) {
	machineLocal := "Every Harness's Machine-local state (.credentials.json, .sandbox_migration, auth.json, " +
		"cloud-config-bundle-cache.json, external_agent_session_imports.json, history.jsonl, installation_id, " +
		"models_cache.json, session_index.jsonl, trust.json, version.json, .migrated at the root, " +
		"config.json at the root, sessions/, archived_sessions/, log/, memories/, memories_extensions/, " +
		"shell_snapshots/, .tmp/, tmp/, cache/, plugins/, worktrees/, secrets/, proxy/, ipc/, db-backups/, " +
		"app-server-daemon/, thread-writer-locks/, rollout-migrations/, mcp-oauth-locks/, projects/, sidecars/, " +
		"*.sqlite, *.sqlite-wal, *.sqlite-shm, *.sqlite-journal) and bytecode litter are skipped on every " +
		"Machine, so a row here would never arrive."
	skillName := "a skill's directory name becomes its '/' command, so it must be lowercase letters, digits " +
		"and hyphens, starting with a letter or a digit. Claude Code would carry the directory onto every " +
		"Machine and never offer the command."
	relative := " Paths are relative to the Config Dir's root and separated by '/'."
	cases := []struct {
		path    string
		section string
		want    string
	}{
		{"", "shared", "'' is not a path the Config Dir can hold: path is empty." + relative},
		{"/etc/passwd", "shared", "'/etc/passwd' is not a path the Config Dir can hold: path is absolute." + relative},
		{"a/../b", "claude", "'a/../b' is not a path the Config Dir can hold: path contains an empty, '.' or '..' segment." + relative},
		{`a\b`, "shared", `'a\b' is not a path the Config Dir can hold: path contains a backslash; the payload is posix-separated.` + relative},
		{"hash", "shared", "'hash' is not a path the Config Dir can hold: path 'hash' at the root is reserved for the content hash." + relative},
		{"auth.json", "shared", "'auth.json' names content the Config Dir never carries. " + machineLocal},
		{"sub/.Credentials.json", "claude", "'sub/.Credentials.json' names content the Config Dir never carries. " + machineLocal},
		{"sessions/a.jsonl", "opencode", "'sessions/a.jsonl' names content the Config Dir never carries. " + machineLocal},
		{"skills/My_Skill/SKILL.md", "shared", "'My_Skill' cannot be a skill: " + skillName},
		{"skills/-x/a/b.md", "pi", "'-x' cannot be a skill: " + skillName},
	}
	fixture := newFixture(t)
	for _, each := range cases {
		t.Run(each.path, func(t *testing.T) {
			err := fixture.config.Create(background, each.path, "x", each.section)
			assertRefused(t, err, 422, each.want)
		})
	}
	fixture.assertStored(t)
	fixture.assertChanges(t, 0)
}

func TestTheSkillNameRuleReachesOnlyTheSkillDirectory(t *testing.T) {
	fixture := newFixture(t)

	fixture.create(t, "shared", "skills/mine/Docs/READ_ME.md", "x")
	fixture.create(t, "shared", "skills/README_FIRST.md", "x")
	fixture.create(t, "shared", "Other/My_Skill/SKILL.md", "x")

	fixture.assertStored(t,
		"shared Other/My_Skill/SKILL.md = x",
		"shared skills/README_FIRST.md = x",
		"shared skills/mine/Docs/READ_ME.md = x",
	)
}

func TestCreateRefusesASectionThatDoesNotExist(t *testing.T) {
	fixture := newFixture(t)

	err := fixture.config.Create(background, "AGENTS.md", "x", "cursor")

	assertRefused(t, err, 422, "'cursor' is not a section of the Config Dir.")
	fixture.assertStored(t)
}

func TestCreateOfAReadOnlyPathIsA403InTheOwningSectionAndInEveryOther(t *testing.T) {
	fixture := newFixture(t)
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")
	cases := []struct {
		name    string
		path    string
		section string
		want    string
	}{
		{"the owning harness section", "CUSTOMCODE.md", "codex", codexReason},
		{"shared shadowing a harness file", "CUSTOMCODE.md", "shared", customcodeShadowReason},
		{"a harness without that file", "CUSTOMCODE.md", "pi", customcodeShadowReason},
		{"shared, inside its own skill", "skills/customcode-parcel/extra.md", "shared", parcelReason},
		{"a harness shadowing a shared skill", "skills/customcode-notebook/SKILL.md", "antigravity", notebookFileShadowReason},
		{"inside an imported skill", "skills/tdd/extra.md", "shared", importedTddReason},
		{"a harness shadowing an imported skill", "skills/tdd/SKILL.md", "claude", importedTddShadowReason},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			err := fixture.config.Create(background, each.path, "x", each.section)
			assertRefused(t, err, 403, each.want)
		})
	}
	fixture.assertStored(t, "shared skills/tdd/SKILL.md = imported")
	fixture.assertChanges(t, 0)
}

func TestCreateAsksPathValidityThenOwnershipThenContentThenConflict(t *testing.T) {
	fixture := newFixture(t)
	fixture.insertUnchecked(t, "claude", "CUSTOMCODE.md", "customcode's words")
	fixture.create(t, "claude", "settings.json", "{}")
	fixture.config.GuardContent(refuseContentNamed("refused"))

	invalidAndOwned := fixture.config.Create(background, "skills/customcode-notebook/../x", "refused", "claude")
	ownedAndRefusedAndTaken := fixture.config.Create(background, "CUSTOMCODE.md", "refused", "claude")
	refusedAndTaken := fixture.config.Create(background, "settings.json", "refused", "claude")
	taken := fixture.config.Create(background, "settings.json", "fine", "claude")

	assertRefused(t, invalidAndOwned, 422, "'skills/customcode-notebook/../x' is not a path the Config Dir can hold: "+
		"path contains an empty, '.' or '..' segment. Paths are relative to the Config Dir's root and separated by '/'.")
	assertRefused(t, ownedAndRefusedAndTaken, 403, claudeReason)
	assertRefused(t, refusedAndTaken, 422, refusingGuardSentence)
	assertRefused(t, taken, 409, "settings.json already exists in the Config Dir.")
	fixture.assertStored(t, "claude CUSTOMCODE.md = customcode's words", "claude settings.json = {}")
}

func TestCreatePathConflicts(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		section string
		want    string
	}{
		{"the same path in the same section", "AGENTS.md", "shared", "AGENTS.md already exists in the Config Dir."},
		{"a shared directory, asked in shared", "commands", "shared",
			"commands is a directory in the Config Dir (Shared), so no file can be stored under that name."},
		{"a shared directory, asked in a harness section", "commands", "pi",
			"commands is a directory in the Config Dir (Shared), so no file can be stored under that name."},
		{"a harness directory, asked in shared", "agents", "shared",
			"agents is a directory in the Config Dir (Claude Code only), so no file can be stored under that name."},
		{"a deeper directory", "commands/review", "codex",
			"commands/review is a directory in the Config Dir (Shared), so no file can be stored under that name."},
		{"a shared file as ancestor, asked in shared", "AGENTS.md/part.md", "shared",
			"AGENTS.md is a file in the Config Dir (Shared), so nothing can be stored inside it."},
		{"a shared file as ancestor, asked in a harness section", "AGENTS.md/a/b.md", "opencode",
			"AGENTS.md is a file in the Config Dir (Shared), so nothing can be stored inside it."},
		{"a harness file as ancestor, asked in shared", "agents/reviewer.md/x", "shared",
			"agents/reviewer.md is a file in the Config Dir (Claude Code only), so nothing can be stored inside it."},
	}
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "words")
	fixture.create(t, "shared", "commands/review/run.md", "review")
	fixture.create(t, "claude", "agents/reviewer.md", "reviewer")
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			err := fixture.config.Create(background, each.path, "x", each.section)
			assertRefused(t, err, 409, each.want)
		})
	}
	fixture.assertStored(t,
		"shared AGENTS.md = words",
		"claude agents/reviewer.md = reviewer",
		"shared commands/review/run.md = review",
	)
	fixture.assertChanges(t, 3)
}

func TestSectionsThatShareNoPayloadDoNotConflict(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "claude", "agents/reviewer.md", "reviewer")
	fixture.create(t, "shared", "AGENTS.md", "shared words")

	fixture.create(t, "pi", "agents", "a file where claude holds a directory")
	fixture.create(t, "codex", "agents/reviewer.md/deeper.md", "under what claude holds as a file")
	fixture.create(t, "pi", "AGENTS.md", "the same path as shared")

	fixture.assertStored(t,
		"pi AGENTS.md = the same path as shared",
		"shared AGENTS.md = shared words",
		"pi agents = a file where claude holds a directory",
		"claude agents/reviewer.md = reviewer",
		"codex agents/reviewer.md/deeper.md = under what claude holds as a file",
	)
}

func TestPathPrefixesAreCaseSensitive(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "Commands/Review.md", "upper")
	fixture.create(t, "shared", "notes_x/a.md", "underscore is no wildcard")
	fixture.create(t, "shared", "notes%/a.md", "percent is no wildcard")

	fixture.create(t, "shared", "commands", "a file beside the directory Commands")
	fixture.create(t, "shared", "Commands/review.md", "lower")
	fixture.create(t, "shared", "notes_", "x")
	fixture.create(t, "shared", "notes", "x")
	deleted := fixture.config.DeleteDirectory(background, "COMMANDS", "shared")
	wildcard := fixture.config.DeleteDirectory(background, "notes_", "shared")
	percent := fixture.config.DeleteDirectory(background, "%", "shared")

	assertRefused(t, deleted, 404, "No such directory in the Config Dir.")
	assertRefused(t, wildcard, 404, "No such directory in the Config Dir.")
	assertRefused(t, percent, 404, "No such directory in the Config Dir.")
	fixture.assertStored(t,
		"shared Commands/Review.md = upper",
		"shared Commands/review.md = lower",
		"shared commands = a file beside the directory Commands",
		"shared notes = x",
		"shared notes%/a.md = percent is no wildcard",
		"shared notes_ = x",
		"shared notes_x/a.md = underscore is no wildcard",
	)
}

func TestDeleteRemovesTheRowOfOneSection(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "shared words")
	fixture.create(t, "pi", "AGENTS.md", "pi words")

	err := fixture.config.Delete(background, "AGENTS.md", "shared")

	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	fixture.assertStored(t, "pi AGENTS.md = pi words")
	fixture.assertChanges(t, 3)
}

func TestDeleteOfAPathTheSectionDoesNotHoldIsA404(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "AGENTS.md", "shared words")

	err := fixture.config.Delete(background, "AGENTS.md", "pi")

	assertRefused(t, err, 404, "No such file in the Config Dir.")
	fixture.assertStored(t, "shared AGENTS.md = shared words")
	fixture.assertChanges(t, 1)
}

func TestDeleteAsksOwnershipBeforeExistence(t *testing.T) {
	fixture := newFixture(t)
	fixture.insertUnchecked(t, "pi", "APPEND_SYSTEM.md", "customcode's words")
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")

	stored := fixture.config.Delete(background, "APPEND_SYSTEM.md", "pi")
	absent := fixture.config.Delete(background, "CUSTOMCODE.md", "claude")
	shadow := fixture.config.Delete(background, "CUSTOMCODE.md", "pi")
	imported := fixture.config.Delete(background, "skills/tdd/SKILL.md", "shared")

	assertRefused(t, stored, 403, piReason)
	assertRefused(t, absent, 403, claudeReason)
	assertRefused(t, shadow, 403, customcodeShadowReason)
	assertRefused(t, imported, 403, importedTddReason)
	fixture.assertStored(t, "pi APPEND_SYSTEM.md = customcode's words", "shared skills/tdd/SKILL.md = imported")
	fixture.assertChanges(t, 0)
}

func TestDeleteDirectoryRemovesEverythingBeneathItInOneSection(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/SKILL.md", "skill")
	fixture.create(t, "shared", "skills/mine/docs/a.md", "a")
	fixture.create(t, "shared", "skills/mine-too/SKILL.md", "the boundary")
	fixture.create(t, "shared", "skills/min", "a file whose name starts the same")
	fixture.create(t, "claude", "skills/mine/SKILL.md", "claude's copy")

	err := fixture.config.DeleteDirectory(background, "skills/mine/", "shared")

	if err != nil {
		t.Fatalf("DeleteDirectory: %v", err)
	}
	fixture.assertStored(t,
		"shared skills/min = a file whose name starts the same",
		"shared skills/mine-too/SKILL.md = the boundary",
		"claude skills/mine/SKILL.md = claude's copy",
	)
	fixture.assertChanges(t, 6)
}

func TestDeleteDirectoryOfADirectoryTheSectionDoesNotHoldIsA404(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "commands/review.md", "review")
	fixture.insertUnchecked(t, "shared", "skills/customcode-notebook/SKILL.md", "notebook")

	otherSection := fixture.config.DeleteDirectory(background, "commands", "pi")
	aFile := fixture.config.DeleteDirectory(background, "commands/review.md", "shared")
	everything := fixture.config.DeleteDirectory(background, "", "shared")
	ownedButAbsent := fixture.config.DeleteDirectory(background, "skills/customcode-parcel", "shared")

	for _, err := range []error{otherSection, aFile, everything, ownedButAbsent} {
		assertRefused(t, err, 404, "No such directory in the Config Dir.")
	}
	fixture.assertStored(t, "shared commands/review.md = review", "shared skills/customcode-notebook/SKILL.md = notebook")
	fixture.assertChanges(t, 1)
}

func TestDeleteDirectoryWithAReadOnlyRowBeneathRefusesWhole(t *testing.T) {
	fixture := newFixture(t)
	fixture.create(t, "shared", "skills/mine/SKILL.md", "mine")
	fixture.insertUnchecked(t, "shared", "skills/customcode-notebook/SKILL.md", "notebook")
	fixture.importSkillFiles(t, "example/skills", "shared", "skills/tdd/SKILL.md")

	all := fixture.config.DeleteDirectory(background, "skills", "shared")
	imported := fixture.config.DeleteDirectory(background, "skills/tdd", "shared")

	assertRefused(t, all, 403, "skills/customcode-notebook/SKILL.md cannot be deleted: "+notebookReason)
	assertRefused(t, imported, 403, "skills/tdd/SKILL.md cannot be deleted: "+importedTddReason)
	fixture.assertStored(t,
		"shared skills/customcode-notebook/SKILL.md = notebook",
		"shared skills/mine/SKILL.md = mine",
		"shared skills/tdd/SKILL.md = imported",
	)
	fixture.assertChanges(t, 1)
}
