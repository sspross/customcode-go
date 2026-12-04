package harnessdoc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/harnessdoc"
)

const expectedTable = "| Harness | Config Dir | Skills | Instructions file | Telemetry | Agent State | Minimum version |\n" +
	"| --- | --- | --- | --- | --- | --- | --- |\n" +
	"| Claude Code | `~/.customcode/claude`, set as `CLAUDE_CONFIG_DIR` | yes | `CLAUDE.md`; customcode's part: `@CUSTOMCODE.md` line in `CLAUDE.md` (deletable) | yes | yes | 2.1.295 |\n" +
	"| Pi | `~/.customcode/pi`, set as `PI_CODING_AGENT_DIR` | yes | `AGENTS.md`; customcode's part: appended to the system prompt (no off switch) | no | yes | 1.1.0 (1.6.1 for the trust prompt) |\n" +
	"| opencode | `~/.customcode/opencode`, set as `OPENCODE_CONFIG_DIR` | yes | `AGENTS.md`; customcode's part: `instructions` entry in `opencode.json` (deletable) | no | yes | 2.2.0 |\n" +
	"| Codex | `~/.customcode/codex`, set as `CODEX_HOME` | yes | `AGENTS.md`; customcode's part: one line in `AGENTS.md` asking the agent to read it (deletable) | no | yes | 0.170.0 (confirmed) |\n" +
	"| Antigravity | `~/.customcode/antigravity`, linked from `~/.gemini/config` | yes | `AGENTS.md`; customcode's part: always-on rule (no off switch) | yes | yes | 1.5.24 (confirmed) |\n"

func readDocsPage(t *testing.T) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "harnesses.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

func TestTheTableHoldsOneRowPerHarnessFromTheFacts(t *testing.T) {
	if got := harnessdoc.Table(harness.All()); got != expectedTable {
		t.Fatalf("Table() =\n%s\nwant\n%s", got, expectedTable)
	}
}

func TestTheColumnsAfterTheHarnessNameAreThoseOfTheSpec(t *testing.T) {
	header, _, _ := strings.Cut(harnessdoc.Table(nil), "\n")
	want := "| Harness | Config Dir | Skills | Instructions file | Telemetry | Agent State | Minimum version |"
	if header != want {
		t.Fatalf("header = %q, want %q", header, want)
	}
}

func TestAnUnsupportedFeatureReadsNo(t *testing.T) {
	table := harnessdoc.Table([]harness.Harness{{
		Label:                "Example",
		ConfigDirTargetTilde: "~/.customcode/example",
		SpawnEnvVar:          "EXAMPLE_HOME",
		UserInstructionsPath: "AGENTS.md",
		InstructionsArrival:  "never",
		MinimumVersion:       "1.0.0",
	}})
	want := "| Example | `~/.customcode/example`, set as `EXAMPLE_HOME` | no | `AGENTS.md`; customcode's part: never | no | no | 1.0.0 |\n"
	if !strings.HasSuffix(table, want) {
		t.Fatalf("Table() =\n%s\nwant a last row\n%s", table, want)
	}
}

func TestTheDocsPageHoldsTheTableOfTheFacts(t *testing.T) {
	page := readDocsPage(t)
	regenerated, err := harnessdoc.ReplaceDocBlock(page)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated != page {
		t.Fatal("docs/harnesses.md differs from the Harness facts; run `make docs`")
	}
	if !strings.Contains(page, expectedTable) {
		t.Fatal("docs/harnesses.md does not hold the expected table")
	}
}

func TestChangingAFactWithoutRegeneratingIsDetected(t *testing.T) {
	page := readDocsPage(t)
	changed := harness.All()
	changed[0].MinimumVersion = "9.9.9"

	regenerated, err := harnessdoc.ReplaceDocBlockFor(page, changed)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated == page {
		t.Fatal("a changed minimum version went undetected")
	}
}

func TestEditingThePageAloneIsDetected(t *testing.T) {
	page := readDocsPage(t)
	edited := strings.Replace(page, "2.1.295", "2.0.0", 1)
	if edited == page {
		t.Fatal("the docs page does not hold the version this test edits")
	}
	regenerated, err := harnessdoc.ReplaceDocBlock(edited)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated == edited {
		t.Fatal("a version edited in the docs page alone went undetected")
	}
}
