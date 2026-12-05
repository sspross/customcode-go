package repocheck_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/repocheck"
)

const architectureDirectory = "docs/architecture"

func namesOfFixture(t *testing.T, files map[string]string) *repocheck.RepositoryNames {
	t.Helper()
	root := t.TempDir()
	var paths []string
	for path, content := range files {
		writeFixture(t, root, path, []byte(content))
		paths = append(paths, path)
	}
	slices.Sort(paths)
	names, err := repocheck.ReadRepositoryNames(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func assertUnknownNames(t *testing.T, names *repocheck.RepositoryNames, markdown string, want ...string) {
	t.Helper()
	got := names.Unknown(markdown)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !slices.Equal(got, want) {
		t.Errorf("unknown names = %q, want %q", got, want)
	}
}

func runtimeFixture(method string) map[string]string {
	return map[string]string{
		"internal/terminal/runtime.go":  "package terminal\n\ntype Runtime struct{}\n\nfunc (runtime *Runtime) " + method + "() {}\n",
		"web/src/spa/hooks/use-poll.ts": "export const usePoll = 1\n",
		"GLOSSARY.md":                   "# Glossary\n\nA Burrow is not code.\n",
		"Makefile":                      "FROZEN_OUTPOST_TAG ?=\n",
	}
}

func TestEveryBacktickedNameInAnArchitectureNoteExistsInTheRepository(t *testing.T) {
	root := repositoryRoot(t)
	paths, err := repocheck.TrackedFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	names, err := repocheck.ReadRepositoryNames(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(architectureDirectory), "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) < 2 {
		t.Fatalf("%s holds %d notes, want one per area", architectureDirectory, len(notes))
	}
	for _, note := range notes {
		content, err := os.ReadFile(note)
		if err != nil {
			t.Fatal(err)
		}
		for _, unknown := range names.Unknown(string(content)) {
			t.Errorf("%s/%s names `%s`, which nothing in the repository spells", architectureDirectory, filepath.Base(note), unknown)
		}
	}
}

func TestTheProtocolNoteSaysItIsInternalWithNoStabilityPromise(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), filepath.FromSlash(architectureDirectory), "outpost-protocol.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(content)), " ")
	for _, sentence := range []string{"The protocol is internal", "no stability promise", "## Frozen for good"} {
		if !strings.Contains(text, sentence) {
			t.Errorf("docs/architecture/outpost-protocol.md does not hold %q", sentence)
		}
	}
}

func TestARenamedSymbolIsReported(t *testing.T) {
	note := "A viewer joins through `Runtime.Attach()`."

	assertUnknownNames(t, namesOfFixture(t, runtimeFixture("Attach")), note)
	assertUnknownNames(t, namesOfFixture(t, runtimeFixture("Join")), note, "Runtime.Attach()")
}

func TestAnIdentifierNoTrackedFileSpellsIsReported(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names, "`Runtime` and `Registry`.", "Registry")
}

func TestAWordOnlyAMarkdownFileSpellsIsReported(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names, "`Burrow`", "Burrow")
}

func TestAPathThatDoesNotExistIsReported(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names,
		"`internal/terminal/runtime.go`, `internal/terminal`, `internal/terminal/registry.go` and `hooks/use-poll.ts`, `hooks/use-push.ts`.",
		"hooks/use-push.ts", "internal/terminal/registry.go")
}

func TestABareFileNameMustBeATrackedFile(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names, "`GLOSSARY.md`, `runtime.go` and `registry.go`", "registry.go")
}

func TestCommandsValuesAndMachinePathsAreNotTreatedAsNames(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names,
		"`make test.frozen-upgrade`, `~/.customcode/outpost`, `/api/telemetry`, `0600`, `/outpost/bin/<os>-<arch>`, `frozen/`")
}

func TestAFileWithoutAnExtensionIsKnownByItsName(t *testing.T) {
	names := namesOfFixture(t, map[string]string{"Makefile": "build:\n", "Dockerfile": "FROM scratch\n"})

	assertUnknownNames(t, names, "`Makefile`, `Dockerfile` and `Rakefile`", "Rakefile")
}

func TestAFencedBlockIsNotRead(t *testing.T) {
	names := namesOfFixture(t, runtimeFixture("Attach"))

	assertUnknownNames(t, names, "Before.\n\n```go\nvar x = `Registry`\n```\n\nAfter `FROZEN_OUTPOST_TAG`.\n")
}

func TestADeadNamePlantedInACopyOfANoteIsReported(t *testing.T) {
	root := repositoryRoot(t)
	paths, err := repocheck.TrackedFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	names, err := repocheck.ReadRepositoryNames(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(architectureDirectory), "outpost-protocol.md"))
	if err != nil {
		t.Fatal(err)
	}
	deadSymbol := "outposthub." + "Renamed" + "AwayHook"
	deadPath := "internal/outposthub/" + "renamed_away.go"
	planted := string(content) + "\nSee `" + deadSymbol + "` in `" + deadPath + "`.\n"

	assertUnknownNames(t, names, planted, deadPath, deadSymbol)
}
