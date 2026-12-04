package outpostconfig_test

import (
	"archive/tar"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

func text(value string) *string { return &value }

func assertState(t *testing.T, states wire.ConfigStates, key string, wantHash, wantError *string) {
	t.Helper()
	state, reported := states[key]
	if !reported {
		t.Errorf("no state reported for %s", key)
		return
	}
	if !reflect.DeepEqual(state.Hash, wantHash) {
		t.Errorf("%s hash = %v; want %v", key, deref(state.Hash), deref(wantHash))
	}
	if !reflect.DeepEqual(state.Error, wantError) {
		t.Errorf("%s error = %v; want %v", key, deref(state.Error), deref(wantError))
	}
}

func deref(value *string) string {
	if value == nil {
		return "<null>"
	}
	return *value
}

func TestAnApplyWritesTheCarriedFilesTheManifestAndTheHash(t *testing.T) {
	m := newMachine(t)

	result := m.apply("claude", payloadTar(t, firstHash,
		file("CLAUDE.md", "hi\n"),
		directory("skills"),
		directory("skills/a"),
		file("skills/a/SKILL.md", "x"),
	))

	if want := (wire.SyncResult{SyncID: syncID, Harness: "claude", OK: true}); result != want {
		t.Fatalf("result = %+v; want %+v", result, want)
	}
	m.assertFile(".customcode/claude/CLAUDE.md", "hi\n")
	m.assertFile(".customcode/claude/skills/a/SKILL.md", "x")
	m.assertFile(".customcode/claude/hash", firstHash+"\n")
	m.assertFile(".customcode/claude/.customcode-manifest.json", `{"paths":["CLAUDE.md","skills/a/SKILL.md"]}`+"\n")
	entries, err := os.ReadDir(m.path(".customcode/claude"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if want := []string{".customcode-manifest.json", "CLAUDE.md", "hash", "skills"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the Config Dir holds %q; want %q", names, want)
	}
	if asked := m.served.askedPaths(); len(asked) != 1 {
		t.Errorf("fetched %q; want one fetch", asked)
	}
}

func TestEveryHarnessIsReportedWithItsHashOrNull(t *testing.T) {
	m := newMachine(t)
	m.mustApply("pi", payloadTar(t, firstHash, file("AGENTS.md", "mine")))

	states := m.applier.States()

	if len(states) != 5 {
		t.Fatalf("%d states reported; want one per Harness", len(states))
	}
	assertState(t, states, "pi", text(firstHash), nil)
	for _, key := range []string{"claude", "opencode", "codex", "antigravity"} {
		assertState(t, states, key, nil, nil)
	}
}

func TestADeletedSkillDisappearsAndAnotherRemovedRowStays(t *testing.T) {
	m := newMachine(t)
	m.mustApply("claude", payloadTar(t, firstHash,
		file("CLAUDE.md", "one"),
		file("notes.md", "kept"),
		file("skills/gone/SKILL.md", "old"),
		file("skills/gone/references/deep.md", "old"),
		file("skills/stays/SKILL.md", "v1"),
	))
	m.write(".customcode/claude/skills/local/SKILL.md", "made on this Machine")
	m.write(".customcode/claude/skills/gone/scratch.txt", "made on this Machine")

	m.mustApply("claude", payloadTar(t, secondHash,
		file("CLAUDE.md", "two"),
		file("skills/stays/SKILL.md", "v2"),
	))

	m.assertAbsent(".customcode/claude/skills/gone/SKILL.md")
	m.assertAbsent(".customcode/claude/skills/gone/references")
	m.assertFile(".customcode/claude/skills/gone/scratch.txt", "made on this Machine")
	m.assertFile(".customcode/claude/skills/local/SKILL.md", "made on this Machine")
	m.assertFile(".customcode/claude/skills/stays/SKILL.md", "v2")
	m.assertFile(".customcode/claude/CLAUDE.md", "two")
	m.assertFile(".customcode/claude/notes.md", "kept")
	m.assertFile(".customcode/claude/hash", secondHash+"\n")
	m.assertFile(".customcode/claude/.customcode-manifest.json", `{"paths":["CLAUDE.md","notes.md","skills/stays/SKILL.md"]}`+"\n")
}

func TestASkillWhollyRemovedLeavesNoDirectory(t *testing.T) {
	m := newMachine(t)
	m.mustApply("claude", payloadTar(t, firstHash, file("skills/gone/references/deep.md", "old"), file("skills/stays/SKILL.md", "v1")))

	m.mustApply("claude", payloadTar(t, secondHash, file("skills/stays/SKILL.md", "v1")))

	m.assertAbsent(".customcode/claude/skills/gone")
}

func TestAManifestEntryWhoseFileIsGoneIsDropped(t *testing.T) {
	m := newMachine(t)
	m.mustApply("claude", payloadTar(t, firstHash, file("CLAUDE.md", "one"), file("notes.md", "kept")))
	if err := os.Remove(m.path(".customcode/claude/notes.md")); err != nil {
		t.Fatal(err)
	}

	m.mustApply("claude", payloadTar(t, secondHash, file("CLAUDE.md", "two")))

	m.assertFile(".customcode/claude/.customcode-manifest.json", `{"paths":["CLAUDE.md"]}`+"\n")
}

func TestMachineLocalPathsAreNeitherOverwrittenNorListed(t *testing.T) {
	m := newMachine(t)
	m.write(".customcode/pi/auth.json", "pi login")
	m.write(".customcode/pi/sessions/one.jsonl", "pi session")
	m.write(".customcode/codex/auth.json", "codex login")
	m.write(".customcode/codex/state.sqlite", "codex state")
	m.write(".customcode/codex/sessions/2026/rollout.jsonl", "codex session")
	m.write(".customcode/codex/skills/.system/builtin/SKILL.md", "codex built-in")

	m.mustApply("pi", payloadTar(t, firstHash,
		file("AGENTS.md", "carried"),
		file("auth.json", "overwritten"),
		file("sessions/one.jsonl", "overwritten"),
		file("sessions/two.jsonl", "planted"),
	))
	m.mustApply("codex", payloadTar(t, firstHash,
		file("AGENTS.md", "carried"),
		file("Auth.JSON", "overwritten"),
		file("state.sqlite", "overwritten"),
		file("nested/other.sqlite-wal", "planted"),
		file("skills/.system/builtin/SKILL.md", "overwritten"),
		file("skills/.SYSTEM/planted/SKILL.md", "planted"),
		file("skills/a/SKILL.md", "x"),
	))
	m.mustApply("codex", payloadTar(t, secondHash, file("AGENTS.md", "carried again")))

	m.assertFile(".customcode/pi/auth.json", "pi login")
	m.assertFile(".customcode/pi/sessions/one.jsonl", "pi session")
	m.assertAbsent(".customcode/pi/sessions/two.jsonl")
	m.assertFile(".customcode/pi/.customcode-manifest.json", `{"paths":["AGENTS.md"]}`+"\n")
	m.assertFile(".customcode/codex/auth.json", "codex login")
	m.assertFile(".customcode/codex/state.sqlite", "codex state")
	m.assertAbsent(".customcode/codex/nested")
	m.assertFile(".customcode/codex/sessions/2026/rollout.jsonl", "codex session")
	m.assertFile(".customcode/codex/skills/.system/builtin/SKILL.md", "codex built-in")
	m.assertAbsent(".customcode/codex/skills/a")
	m.assertFile(".customcode/codex/.customcode-manifest.json", `{"paths":["AGENTS.md"]}`+"\n")
}

func TestAManifestNeverGetsAMachineLocalFileDeleted(t *testing.T) {
	m := newMachine(t)
	m.write(".customcode/codex/skills/a/auth.json", "a login")
	m.write(".customcode/codex/skills/.system/builtin/SKILL.md", "codex built-in")
	m.write(".customcode/codex/skills/kept/SKILL.md", "a directory entry")
	m.write(".customcode/codex/.customcode-manifest.json", `{"paths":["skills/a/auth.json","skills/.system/builtin/SKILL.md","skills/kept","skills/../../outside.txt"]}`)
	m.write(".customcode/outside.txt", "outside the Config Dir")

	m.mustApply("codex", payloadTar(t, firstHash, file("AGENTS.md", "carried")))

	m.assertFile(".customcode/codex/skills/a/auth.json", "a login")
	m.assertFile(".customcode/codex/skills/.system/builtin/SKILL.md", "codex built-in")
	m.assertFile(".customcode/codex/skills/kept/SKILL.md", "a directory entry")
	m.assertFile(".customcode/outside.txt", "outside the Config Dir")
	m.assertFile(".customcode/codex/.customcode-manifest.json", `{"paths":["AGENTS.md"]}`+"\n")
}

func TestATarThatLeavesTheConfigDirOrHoldsALinkIsRefused(t *testing.T) {
	cases := map[string][]member{
		"a parent segment":       {file("hash", firstHash), file("AGENTS.md", "carried"), file("../escaped.md", "out")},
		"a nested parent":        {file("hash", firstHash), file("AGENTS.md", "carried"), file("skills/../../escaped.md", "out")},
		"an absolute path":       {file("hash", firstHash), file("AGENTS.md", "carried"), file("/tmp/escaped.md", "out")},
		"a symlink":              {file("hash", firstHash), file("AGENTS.md", "carried"), {name: "link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"}},
		"a hard link":            {file("hash", firstHash), file("AGENTS.md", "carried"), {name: "link", typeflag: tar.TypeLink, linkname: "AGENTS.md"}},
		"a device":               {file("hash", firstHash), file("AGENTS.md", "carried"), {name: "device", typeflag: tar.TypeChar}},
		"the manifest's name":    {file("hash", firstHash), file("AGENTS.md", "carried"), file(".customcode-manifest.json", `{"paths":["auth.json"]}`)},
		"a second hash":          {file("hash", firstHash), file("AGENTS.md", "carried"), file("hash", secondHash)},
		"no hash":                {file("AGENTS.md", "carried")},
		"a hash that is no hash": {file("hash", "../../escaped"), file("AGENTS.md", "carried")},
	}
	for name, members := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)

			result := m.apply("pi", rawTar(t, members...))

			if result.OK || result.Error == "" {
				t.Fatalf("result = %+v; want a refusal", result)
			}
			m.assertAbsent(".customcode/pi")
			m.assertAbsent(".customcode/escaped.md")
			m.assertAbsent("escaped.md")
			assertState(t, m.applier.States(), "pi", nil, text(result.Error))
		})
	}
}

func TestBytesThatAreNoTarAreRefused(t *testing.T) {
	m := newMachine(t)

	result := m.apply("pi", []byte("<html>not a tar</html>"))

	if result.OK || result.Error == "" {
		t.Fatalf("result = %+v; want a refusal", result)
	}
	m.assertAbsent(".customcode/pi")
}

func TestAFailingApplyIsTriedThreeTimesAndReportedForItsHarnessOnly(t *testing.T) {
	m := newMachine(t)
	m.mustApply("claude", payloadTar(t, firstHash, file("CLAUDE.md", "one")))
	failing := wire.ConfigTarPath("failing")
	m.served.serve(failing, answer{status: http.StatusNotFound, body: []byte("gone")})

	result := m.applier.Apply(context.Background(), wire.Sync{SyncID: "failing", Harness: "pi", URL: failing})

	if result.OK || !strings.Contains(result.Error, "404 Not Found") || result.SyncID != "failing" || result.Harness != "pi" {
		t.Fatalf("result = %+v; want a failure naming the server's answer", result)
	}
	if asked := m.served.askedPaths(); len(asked) != 4 {
		t.Errorf("fetched %q; want the first apply's fetch and three attempts", asked)
	}
	if want := []time.Duration{5 * time.Second, 5 * time.Second}; !reflect.DeepEqual(m.sleeps, want) {
		t.Errorf("slept %v; want %v", m.sleeps, want)
	}
	m.assertAbsent(".customcode/pi/hash")
	states := m.applier.States()
	assertState(t, states, "pi", nil, text(result.Error))
	assertState(t, states, "claude", text(firstHash), nil)

	m.mustApply("codex", payloadTar(t, secondHash, file("AGENTS.md", "carried")))
	assertState(t, m.applier.States(), "codex", text(secondHash), nil)
}

func TestAnApplyThatSucceedsOnALaterAttemptIsOKAndClearsTheError(t *testing.T) {
	m := newMachine(t)
	path := wire.ConfigTarPath(syncID)
	m.served.serve(path, answer{failsWith: errors.New("connection refused")})
	if result := m.applier.Apply(context.Background(), wire.Sync{SyncID: syncID, Harness: "pi", URL: path}); result.OK || !strings.Contains(result.Error, "connection refused") {
		t.Fatalf("result = %+v; want a failure carrying the fetch error", result)
	}
	m.sleeps = nil
	m.served.serve(path,
		answer{failsWith: errors.New("connection refused")},
		answer{status: http.StatusOK, body: payloadTar(t, firstHash, file("AGENTS.md", "carried"))},
	)

	result := m.applier.Apply(context.Background(), wire.Sync{SyncID: syncID, Harness: "pi", URL: path})

	if !result.OK || result.Error != "" {
		t.Fatalf("result = %+v; want success on the second attempt", result)
	}
	if len(m.sleeps) != 1 {
		t.Errorf("slept %v; want one pause", m.sleeps)
	}
	assertState(t, m.applier.States(), "pi", text(firstHash), nil)
}

func TestAFailedApplyKeepsTheEarlierHashBesideItsError(t *testing.T) {
	m := newMachine(t)
	m.mustApply("pi", payloadTar(t, firstHash, file("AGENTS.md", "carried")))

	result := m.apply("pi", rawTar(t, file("hash", secondHash), file("../escaped.md", "out")))

	assertState(t, m.applier.States(), "pi", text(firstHash), text(result.Error))
	m.assertFile(".customcode/pi/AGENTS.md", "carried")
}

func TestAnUnknownHarnessIsAnsweredWithoutAFetch(t *testing.T) {
	m := newMachine(t)

	result := m.applier.Apply(context.Background(), wire.Sync{SyncID: syncID, Harness: "cursor", URL: wire.ConfigTarPath(syncID)})

	if want := (wire.SyncResult{SyncID: syncID, Harness: "cursor", Error: `unknown harness "cursor"`}); result != want {
		t.Fatalf("result = %+v; want %+v", result, want)
	}
	if asked := m.served.askedPaths(); len(asked) != 0 {
		t.Errorf("fetched %q; want no fetch", asked)
	}
	if len(m.applier.States()) != 5 {
		t.Errorf("states = %v; want the five Harnesses only", m.applier.States())
	}
}

func TestAURLThatIsNoPathOnTheServerIsNotFetched(t *testing.T) {
	m := newMachine(t)

	result := m.applier.Apply(context.Background(), wire.Sync{SyncID: syncID, Harness: "pi", URL: "//other.example/outpost/config/x.tar"})

	if result.OK || result.Error == "" {
		t.Fatalf("result = %+v; want a refusal", result)
	}
	if asked := m.served.askedPaths(); len(asked) != 0 {
		t.Errorf("fetched %q; want no fetch", asked)
	}
}

func TestALinkInTheConfigDirThatLeavesItIsNotWrittenThrough(t *testing.T) {
	m := newMachine(t)
	outside := filepath.Join(m.home, "elsewhere")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(m.path(".customcode/pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, m.path(".customcode/pi/prompts")); err != nil {
		t.Fatal(err)
	}

	result := m.apply("pi", payloadTar(t, firstHash, file("prompts/review.md", "carried")))

	if result.OK {
		t.Fatalf("result = %+v; want a failure", result)
	}
	m.assertAbsent("elsewhere/review.md")
	m.assertAbsent(".customcode/pi/hash")
}

func TestAFileThatIsALinkIsReplacedNotWrittenThrough(t *testing.T) {
	m := newMachine(t)
	m.write("elsewhere/notes.md", "the user's own")
	if err := os.MkdirAll(m.path(".customcode/pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(m.path("elsewhere/notes.md"), m.path(".customcode/pi/AGENTS.md")); err != nil {
		t.Fatal(err)
	}

	m.mustApply("pi", payloadTar(t, firstHash, file("AGENTS.md", "carried")))

	m.assertFile("elsewhere/notes.md", "the user's own")
	m.assertFile(".customcode/pi/AGENTS.md", "carried")
}

func TestCarriedFilesAreReadableAndTheDirectoriesTraversable(t *testing.T) {
	m := newMachine(t)

	m.mustApply("claude", payloadTar(t, firstHash, file("skills/a/SKILL.md", "x")))

	for relative, want := range map[string]os.FileMode{
		".customcode/claude/skills/a/SKILL.md": 0o644,
		".customcode/claude/skills/a":          0o755,
		".customcode/claude/hash":              0o644,
	} {
		info, err := os.Stat(m.path(relative))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s has permissions %o; want %o", relative, info.Mode().Perm(), want)
		}
	}
}

func TestAnApplyLeavesNoStagingFileBehind(t *testing.T) {
	m := newMachine(t)

	m.mustApply("claude", payloadTar(t, firstHash, file("CLAUDE.md", "one"), file("skills/a/SKILL.md", "x")))

	err := filepath.WalkDir(m.path(".customcode/claude"), func(path string, _ os.DirEntry, err error) error {
		if strings.Contains(filepath.Base(path), "staging") {
			t.Errorf("%s was left behind", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
