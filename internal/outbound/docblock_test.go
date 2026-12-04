package outbound_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/outbound"
)

func readDocsPage(t *testing.T) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "what-leaves-your-machines.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(page)
}

func withConnections(t *testing.T, connections []outbound.Connection) {
	t.Helper()
	original := outbound.Connections
	outbound.Connections = connections
	t.Cleanup(func() { outbound.Connections = original })
}

func TestDocsPageListsExactlyTheConnectionsOfTheTable(t *testing.T) {
	page := readDocsPage(t)
	regenerated, err := outbound.ReplaceDocBlock(page)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated != page {
		t.Fatal("docs/what-leaves-your-machines.md differs from the outbound table; run `make docs`")
	}
}

func TestDocsPageNamesEveryHostOfTheTable(t *testing.T) {
	page := readDocsPage(t)
	for _, host := range []string{
		"`codeload.github.com`",
		"`api.anthropic.com`",
		"`update.code.visualstudio.com`",
		"`vscode.download.prss.microsoft.com`",
		"`github.com`",
		"`release-assets.githubusercontent.com`",
	} {
		if !strings.Contains(page, host) {
			t.Errorf("the docs page does not name %s", host)
		}
	}
}

func TestEditingTheDocsPageAloneIsDetected(t *testing.T) {
	page := readDocsPage(t)
	edited := strings.Replace(page, "`codeload.github.com`", "`codeload.github.com`, `api.github.com`", 1)
	if edited == page {
		t.Fatal("the docs page does not hold the host this test edits")
	}
	regenerated, err := outbound.ReplaceDocBlock(edited)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated == edited {
		t.Fatal("a host added to the docs page alone went undetected")
	}
}

func TestEditingTheTableAloneIsDetected(t *testing.T) {
	page := readDocsPage(t)
	withConnections(t, append([]outbound.Connection{{
		Feature: "Update check",
		Program: outbound.Server,
		Hosts:   []string{"updates.example"},
		When:    "at every start",
	}}, outbound.Connections...))

	regenerated, err := outbound.ReplaceDocBlock(page)
	if err != nil {
		t.Fatal(err)
	}
	if regenerated == page {
		t.Fatal("a connection added to the table alone went undetected")
	}
}

func TestReplaceDocBlockRewritesOnlyTheLinesBetweenTheMarkers(t *testing.T) {
	withConnections(t, []outbound.Connection{
		{Feature: "Skill import", Program: outbound.Server, Hosts: []string{"one.example", "two.example"}, When: "on import"},
		{Feature: "Own server", Program: outbound.Outpost, OwnServer: true, When: "always"},
	})
	page := "# Title\n\nBefore.\n\n<!-- outbound-list:start -->\nstale\n<!-- outbound-list:end -->\n\nAfter.\n"

	regenerated, err := outbound.ReplaceDocBlock(page)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Title\n\nBefore.\n\n<!-- outbound-list:start -->\n" +
		"| Feature | From | To | When |\n" +
		"| --- | --- | --- | --- |\n" +
		"| Skill import | server | `one.example`, `two.example` | on import |\n" +
		"| Own server | Outpost | your own server, at the URL the Outpost was enrolled with | always |\n" +
		"<!-- outbound-list:end -->\n\nAfter.\n"
	if regenerated != want {
		t.Fatalf("got:\n%s\nwant:\n%s", regenerated, want)
	}
}

func TestReplaceDocBlockRefusesAPageWithoutBothMarkers(t *testing.T) {
	for _, page := range []string{
		"no markers at all\n",
		"<!-- outbound-list:start -->\nonly the start\n",
		"only the end\n<!-- outbound-list:end -->\n",
		"<!-- outbound-list:end -->\nreversed\n<!-- outbound-list:start -->\n",
	} {
		if _, err := outbound.ReplaceDocBlock(page); err == nil {
			t.Errorf("ReplaceDocBlock accepted %q", page)
		}
	}
}
