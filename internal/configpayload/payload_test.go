package configpayload_test

import (
	"context"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/configpayload"
	"github.com/sspross/customcode-go/internal/harness"
)

func TestAnEmptyStoreHashesToTheDigestOfNothing(t *testing.T) {
	created := newFixture(t)
	for _, owner := range harness.All() {
		if got := created.payload(t, owner).Hash(); got != emptyStoreHash {
			t.Fatalf("%s hash = %s, want %s", owner.Key, got, emptyStoreHash)
		}
	}
}

func TestTheHashCoversNamesKindsSizesAndContentInNameOrder(t *testing.T) {
	created := newFixture(t)
	created.createOneSkill(t)
	if got := created.payload(t, harness.ClaudeCode).Hash(); got != oneSkillHash {
		t.Fatalf("hash = %s, want %s", got, oneSkillHash)
	}
}

func TestTheHashCountsASizeInBytesAndHashesAnEmptyFile(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "notes/ü.md", "héllo ✓")
	created.create(t, harness.SharedSection, "empty", "")
	const want = "343d42169aa6fe071805b9a7081715e6c940c0c927974fffd0dbe919533981e9"
	if got := created.payload(t, harness.Pi).Hash(); got != want {
		t.Fatalf("hash = %s, want %s", got, want)
	}
}

func TestMembersAreOrderedByTheBytesOfTheirNames(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "a.md", "lower")
	created.create(t, harness.SharedSection, "Z.md", "upper")
	created.create(t, harness.SharedSection, "a/b.md", "nested")
	created.create(t, harness.SharedSection, "a-b.md", "dash")
	payload := created.payload(t, harness.Codex)
	const want = "377e8d5149bcfc5e34fa6b4be63307334e900bdd9a810552a6f5b2007c0f1f9b"
	if got := payload.Hash(); got != want {
		t.Fatalf("hash = %s, want %s", got, want)
	}
	wantOrder := []string{"shared Z.md", "shared a-b.md", "shared a.md", "shared a/b.md"}
	if got := entryLines(payload.Entries()); !slices.Equal(got, wantOrder) {
		t.Fatalf("entries:\n got  %q\n want %q", got, wantOrder)
	}
}

func TestTheSectionOfARowIsNotHashed(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.Pi.Key, "CLAUDE.md", "hi\n")
	created.create(t, harness.Pi.Key, "skills/a/SKILL.md", "x")
	if got := created.payload(t, harness.Pi).Hash(); got != oneSkillHash {
		t.Fatalf("hash = %s, want %s", got, oneSkillHash)
	}
}

func TestAnEditInOneSectionMovesOnlyTheHashesItReaches(t *testing.T) {
	created := newFixture(t)
	created.createOneSkill(t)
	created.create(t, harness.Pi.Key, "AGENTS.md", "pi")
	before := created.hashes(t)

	created.save(t, harness.Pi.Key, "AGENTS.md", "pi, edited")
	afterHarnessEdit := created.hashes(t)
	for _, owner := range harness.All() {
		moved := before[owner.Key] != afterHarnessEdit[owner.Key]
		if moved != (owner.Key == harness.Pi.Key) {
			t.Fatalf("after an edit in the Pi section, %s hash moved = %t", owner.Key, moved)
		}
	}

	created.save(t, harness.SharedSection, "CLAUDE.md", "hi, edited\n")
	afterSharedEdit := created.hashes(t)
	for _, owner := range harness.All() {
		if afterHarnessEdit[owner.Key] == afterSharedEdit[owner.Key] {
			t.Fatalf("after an edit in the shared section, %s hash did not move", owner.Key)
		}
	}
}

func TestASharedEditBehindAHarnessOverrideDoesNotMoveThatHarness(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "AGENTS.md", "shared")
	created.create(t, harness.SharedSection, "skills/a/SKILL.md", "shared")
	created.create(t, harness.Opencode.Key, "AGENTS.md", "own")
	created.create(t, harness.Opencode.Key, "skills/a/SKILL.md", "own")
	before := created.hashes(t)

	created.save(t, harness.SharedSection, "AGENTS.md", "shared, edited")
	created.save(t, harness.SharedSection, "skills/a/SKILL.md", "shared, edited")
	after := created.hashes(t)
	for _, owner := range harness.All() {
		moved := before[owner.Key] != after[owner.Key]
		if moved == (owner.Key == harness.Opencode.Key) {
			t.Fatalf("%s hash moved = %t", owner.Key, moved)
		}
	}
}

func TestAHarnessRowWinsOverTheSharedRowOfTheSamePath(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "AGENTS.md", "shared")
	created.create(t, harness.SharedSection, "notes.md", "shared notes")
	created.create(t, harness.Codex.Key, "AGENTS.md", "codex")

	payload := created.payload(t, harness.Codex)
	want := []configpayload.Entry{
		{Path: "AGENTS.md", SizeBytes: 5, Section: harness.Codex.Key},
		{Path: "notes.md", SizeBytes: 12, Section: harness.SharedSection},
	}
	if got := payload.Entries(); !slices.Equal(got, want) {
		t.Fatalf("entries:\n got  %+v\n want %+v", got, want)
	}
	file, found := payload.File("AGENTS.md")
	if !found || file.Content != "codex" || file.Section != harness.Codex.Key {
		t.Fatalf("File(AGENTS.md) = %+v, %t", file, found)
	}
	other := created.payload(t, harness.Pi)
	file, found = other.File("AGENTS.md")
	if !found || file.Content != "shared" || file.Section != harness.SharedSection {
		t.Fatalf("Pi File(AGENTS.md) = %+v, %t", file, found)
	}
}

func TestAHarnessRowUnderASkillRemovesEverySharedFileOfThatSkill(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "skills/a/SKILL.md", "shared a")
	created.create(t, harness.SharedSection, "skills/a/scripts/run.sh", "shared script")
	created.create(t, harness.SharedSection, "skills/a/reference.md", "shared reference")
	created.create(t, harness.SharedSection, "skills/ab/SKILL.md", "shared ab")
	created.create(t, harness.SharedSection, "skills/b/SKILL.md", "shared b")
	created.create(t, harness.Pi.Key, "skills/a/SKILL.md", "pi a")

	payload := created.payload(t, harness.Pi)
	want := []string{"pi skills/a/SKILL.md", "shared skills/ab/SKILL.md", "shared skills/b/SKILL.md"}
	if got := entryLines(payload.Entries()); !slices.Equal(got, want) {
		t.Fatalf("Pi entries:\n got  %q\n want %q", got, want)
	}
	if file, found := payload.File("skills/a/reference.md"); found {
		t.Fatalf("File(skills/a/reference.md) = %+v, want it gone with the shared skill", file)
	}

	wantShared := []string{
		"shared skills/a/SKILL.md", "shared skills/a/reference.md", "shared skills/a/scripts/run.sh",
		"shared skills/ab/SKILL.md", "shared skills/b/SKILL.md",
	}
	if got := entryLines(created.payload(t, harness.Codex).Entries()); !slices.Equal(got, wantShared) {
		t.Fatalf("Codex entries:\n got  %q\n want %q", got, wantShared)
	}
}

func TestAHarnessFileBesideTheSkillsLeavesTheSharedSkillsAlone(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.SharedSection, "skills/a/SKILL.md", "shared a")
	created.create(t, harness.Pi.Key, "skills/README.md", "pi")

	want := []string{"pi skills/README.md", "shared skills/a/SKILL.md"}
	if got := entryLines(created.payload(t, harness.Pi).Entries()); !slices.Equal(got, want) {
		t.Fatalf("entries:\n got  %q\n want %q", got, want)
	}
}

func TestTheStoredListingNamesEveryRowByPathThenSection(t *testing.T) {
	created := newFixture(t)
	created.create(t, harness.Pi.Key, "AGENTS.md", "pi")
	created.create(t, harness.SharedSection, "skills/a/SKILL.md", "é")
	created.create(t, harness.SharedSection, "AGENTS.md", "shared")
	created.create(t, harness.ClaudeCode.Key, "AGENTS.md", "claude code")

	got, err := configpayload.StoredEntries(context.Background(), created.config)
	if err != nil {
		t.Fatalf("StoredEntries: %v", err)
	}
	want := []configpayload.Entry{
		{Path: "AGENTS.md", SizeBytes: 11, Section: harness.ClaudeCode.Key},
		{Path: "AGENTS.md", SizeBytes: 2, Section: harness.Pi.Key},
		{Path: "AGENTS.md", SizeBytes: 6, Section: harness.SharedSection},
		{Path: "skills/a/SKILL.md", SizeBytes: 2, Section: harness.SharedSection},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("stored entries:\n got  %+v\n want %+v", got, want)
	}
}
