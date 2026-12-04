package configstore_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/configstore"
)

func shippedInstructions(text string) []configstore.File {
	return []configstore.File{
		{Section: "shared", Path: "skills/customcode-notebook/SKILL.md", Content: "notebook"},
		{Section: "claude", Path: "CUSTOMCODE.md", Content: text},
	}
}

func (f *fixture) writeDeployOwned(t *testing.T, shipped []configstore.File) {
	t.Helper()
	if err := f.config.WriteDeployOwned(context.Background(), shipped); err != nil {
		t.Fatalf("WriteDeployOwned: %v", err)
	}
}

func (f *fixture) seedOnce(t *testing.T, harnessKey string, seeds []configstore.File) {
	t.Helper()
	if err := f.config.SeedOnce(context.Background(), harnessKey, seeds); err != nil {
		t.Fatalf("SeedOnce(%s): %v", harnessKey, err)
	}
}

func TestWritingTheDeployOwnedFilesCreatesTheirRows(t *testing.T) {
	f := newFixture(t)

	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.assertStored(t,
		"claude CUSTOMCODE.md = first release",
		"shared skills/customcode-notebook/SKILL.md = notebook",
	)
	f.assertChanges(t, 1)
}

func TestWritingTheSameDeployOwnedFilesAgainChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.assertChanges(t, 1)
}

func TestADeployOwnedRowThatDiffersFromTheShippedTextIsOverwritten(t *testing.T) {
	f := newFixture(t)
	f.insertUnchecked(t, "claude", "CUSTOMCODE.md", "edited in the database")

	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.assertStored(t,
		"claude CUSTOMCODE.md = first release",
		"shared skills/customcode-notebook/SKILL.md = notebook",
	)
}

func TestADeployOwnedRowNoLongerShippedIsDeleted(t *testing.T) {
	f := newFixture(t)
	f.insertUnchecked(t, "shared", "skills/customcode-notebook/reference.md", "left the release")
	f.insertUnchecked(t, "shared", "skills/customcode-parcel/SKILL.md", "left the release")
	f.insertUnchecked(t, "pi", "APPEND_SYSTEM.md", "left the release")

	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.assertStored(t,
		"claude CUSTOMCODE.md = first release",
		"shared skills/customcode-notebook/SKILL.md = notebook",
	)
}

func TestWritingTheDeployOwnedFilesLeavesEveryOtherRowAlone(t *testing.T) {
	f := newFixture(t)
	f.create(t, "claude", "CLAUDE.md", "the user's")
	f.create(t, "shared", "skills/tdd/SKILL.md", "the user's skill")
	f.create(t, "pi", "CUSTOMCODE.md.bak", "the user's")
	changesBefore := f.changes

	f.writeDeployOwned(t, shippedInstructions("first release"))

	f.assertStored(t,
		"claude CLAUDE.md = the user's",
		"claude CUSTOMCODE.md = first release",
		"pi CUSTOMCODE.md.bak = the user's",
		"shared skills/customcode-notebook/SKILL.md = notebook",
		"shared skills/tdd/SKILL.md = the user's skill",
	)
	f.assertChanges(t, changesBefore+1)
}

func TestAShippedFileOutsideTheDeployOwnedSetIsRefusedAndNothingIsWritten(t *testing.T) {
	f := newFixture(t)

	err := f.config.WriteDeployOwned(context.Background(), []configstore.File{
		{Section: "claude", Path: "CUSTOMCODE.md", Content: "first release"},
		{Section: "pi", Path: "CUSTOMCODE.md", Content: "not Pi's instructions file"},
	})

	if err == nil {
		t.Fatal("WriteDeployOwned accepted a file outside the deploy-owned set")
	}
	f.assertStored(t)
	f.assertChanges(t, 0)
}

func TestSeedingAHarnessWritesItsFilesOnce(t *testing.T) {
	f := newFixture(t)
	seeds := []configstore.File{
		{Section: "claude", Path: "CLAUDE.md", Content: "seeded"},
		{Section: "claude", Path: "settings.json", Content: "{}"},
	}

	f.seedOnce(t, "claude", seeds)

	f.assertStored(t, "claude CLAUDE.md = seeded", "claude settings.json = {}")
	f.assertChanges(t, 1)
}

func TestASeededHarnessIsNeverSeededAgain(t *testing.T) {
	f := newFixture(t)
	seeds := []configstore.File{
		{Section: "claude", Path: "CLAUDE.md", Content: "seeded"},
		{Section: "claude", Path: "settings.json", Content: "{}"},
	}
	f.seedOnce(t, "claude", seeds)
	if err := f.config.Save(context.Background(), "CLAUDE.md", "edited by the user", "claude"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := f.config.Delete(context.Background(), "settings.json", "claude"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	changesBefore := f.changes

	f.seedOnce(t, "claude", seeds)

	f.assertStored(t, "claude CLAUDE.md = edited by the user")
	f.assertChanges(t, changesBefore)
}

func TestEachHarnessIsSeededOnItsOwn(t *testing.T) {
	f := newFixture(t)
	f.seedOnce(t, "claude", []configstore.File{{Section: "claude", Path: "CLAUDE.md", Content: "seeded"}})

	f.seedOnce(t, "pi", []configstore.File{{Section: "pi", Path: "AGENTS.md", Content: "seeded later"}})

	f.assertStored(t, "pi AGENTS.md = seeded later", "claude CLAUDE.md = seeded")
}

func TestSeedingKeepsARowThatAlreadyHoldsTheSeedPath(t *testing.T) {
	f := newFixture(t)
	f.insertUnchecked(t, "pi", "AGENTS.md", "already there")

	f.seedOnce(t, "pi", []configstore.File{
		{Section: "pi", Path: "AGENTS.md", Content: "seeded"},
		{Section: "pi", Path: "settings.json", Content: "{}"},
	})

	f.assertStored(t, "pi AGENTS.md = already there", "pi settings.json = {}")
}

func TestASeedOutsideTheHarnessSectionIsRefused(t *testing.T) {
	f := newFixture(t)

	err := f.config.SeedOnce(context.Background(), "pi", []configstore.File{
		{Section: "claude", Path: "CLAUDE.md", Content: "seeded"},
	})

	if err == nil {
		t.Fatal("SeedOnce accepted a seed of another section")
	}
	f.assertStored(t)
}
