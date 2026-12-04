package docblock_test

import (
	"errors"
	"testing"

	"github.com/sspross/customcode-go/internal/docblock"
)

func TestReplaceRewritesOnlyTheLinesBetweenTheMarkers(t *testing.T) {
	page := "# Title\n\nBefore.\n\n<!-- harness-table:start -->\nstale\n<!-- harness-table:end -->\n\nAfter.\n"

	replaced, err := docblock.Replace(page, "harness-table", "fresh one\nfresh two\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Title\n\nBefore.\n\n<!-- harness-table:start -->\nfresh one\nfresh two\n<!-- harness-table:end -->\n\nAfter.\n"
	if replaced != want {
		t.Fatalf("Replace() = %q, want %q", replaced, want)
	}
}

func TestReplaceLeavesABlockOfAnotherNameAlone(t *testing.T) {
	page := "<!-- other:start -->\nkept\n<!-- other:end -->\n<!-- harness-table:start -->\n<!-- harness-table:end -->\n"

	replaced, err := docblock.Replace(page, "harness-table", "fresh\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "<!-- other:start -->\nkept\n<!-- other:end -->\n<!-- harness-table:start -->\nfresh\n<!-- harness-table:end -->\n"
	if replaced != want {
		t.Fatalf("Replace() = %q, want %q", replaced, want)
	}
}

func TestReplaceRefusesAPageWithoutBothMarkersInOrder(t *testing.T) {
	for _, page := range []string{
		"no markers\n",
		"<!-- harness-table:start -->\nno end\n",
		"<!-- harness-table:end -->\nno start\n",
		"<!-- harness-table:end -->\n<!-- harness-table:start -->\n",
		"text <!-- harness-table:start -->\n<!-- harness-table:end -->",
	} {
		if _, err := docblock.Replace(page, "harness-table", "fresh\n"); !errors.Is(err, docblock.ErrMarkers) {
			t.Errorf("Replace(%q) error = %v, want ErrMarkers", page, err)
		}
	}
}
