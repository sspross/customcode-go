package startedprograms_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/startedprograms"
)

func TestTheTableHasOneLinePerProgram(t *testing.T) {
	got := startedprograms.Table([]startedprograms.Program{
		{Feature: "Repo status", Runs: "`git`", When: "on request", Connections: "none", CallSites: []string{"internal/repostatus/collector.go"}},
	})
	want := "| Feature | The Outpost runs | When | Connections of that program |\n| --- | --- | --- | --- |\n" +
		"| Repo status | `git` | on request | none |\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestThePageNamesTheProgramsTheTicketDemands(t *testing.T) {
	table := startedprograms.Table(startedprograms.ByTheOutpost)
	for _, program := range []string{
		"`git`", "`gh`", "`code` CLI", "`code tunnel status`", "`apt-get -s upgrade`",
		"`claude --version`", "`pi --version`", "`opencode --version`", "`codex --version`", "`agy --version`", "`gh --version`",
	} {
		if !strings.Contains(table, program) {
			t.Errorf("the table of started programs does not name %s", program)
		}
	}
}

func TestEveryRowNamesWhereItsProgramIsStarted(t *testing.T) {
	for _, program := range startedprograms.ByTheOutpost {
		if len(program.CallSites) == 0 {
			t.Errorf("the row %q (%s) names no call site", program.Feature, program.Runs)
		}
	}
}

func TestReplacingTheBlockLeavesTheProseAlone(t *testing.T) {
	page := "Before.\n<!-- started-programs:start -->\nstale\n<!-- started-programs:end -->\nAfter.\n"
	replaced, err := startedprograms.ReplaceDocBlock(page)
	if err != nil {
		t.Fatal(err)
	}
	want := "Before.\n<!-- started-programs:start -->\n" + startedprograms.Table(startedprograms.ByTheOutpost) + "<!-- started-programs:end -->\nAfter.\n"
	if replaced != want {
		t.Fatalf("got:\n%s", replaced)
	}
}
