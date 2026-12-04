package layout_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/layout"
)

const (
	twoPanesInARow = `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` +
		`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":2,"minified":false}]}`
	twoMinifiedPanes = `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` +
		`{"type":"pane","terminal_id":1,"minified":true},{"type":"pane","terminal_id":2,"minified":true}]}`
)

func reconciled(t *testing.T, stored string, terminalIDs ...int) string {
	t.Helper()
	node := layout.Reconcile([]byte(stored), terminalIDs)
	if node == nil {
		return "null"
	}
	encoded, err := json.Marshal(node)
	if err != nil {
		t.Fatalf("encode the reconciled layout: %v", err)
	}
	return string(encoded)
}

func TestReconcile(t *testing.T) {
	cases := []struct {
		name        string
		stored      string
		terminalIDs []int
		want        string
	}{
		{
			name:   "no Terminals is no layout",
			stored: twoPanesInARow,
			want:   "null",
		},
		{
			name:        "an empty tree falls back to a single pane",
			stored:      `{}`,
			terminalIDs: []int{42},
			want:        `{"type":"pane","terminal_id":42,"minified":false}`,
		},
		{
			name:        "a valid tree with all ids present is preserved",
			stored:      twoPanesInARow,
			terminalIDs: []int{1, 2},
			want:        twoPanesInARow,
		},
		{
			name:        "an orphan pane is pruned and the split collapses to the survivor",
			stored:      twoPanesInARow,
			terminalIDs: []int{1},
			want:        `{"type":"pane","terminal_id":1,"minified":false}`,
		},
		{
			name: "a nested split prunes and collapses recursively",
			stored: `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":1},` +
				`{"type":"split","dir":"col","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":2},{"type":"pane","terminal_id":3}]}]}`,
			terminalIDs: []int{1, 2},
			want:        twoPanesInARow,
		},
		{
			name:        "a homeless Terminal is appended to a root row with equal sizes",
			stored:      `{"type":"split","dir":"row","sizes":[0.75,0.25],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`,
			terminalIDs: []int{1, 2, 3, 4},
			want: `{"type":"split","dir":"row","sizes":[0.25,0.25,0.25,0.25],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":2,"minified":false},` +
				`{"type":"pane","terminal_id":3,"minified":false},{"type":"pane","terminal_id":4,"minified":false}]}`,
		},
		{
			name:        "a homeless Terminal beside a root column wraps both in a row",
			stored:      `{"type":"split","dir":"col","sizes":[0.75,0.25],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`,
			terminalIDs: []int{1, 2, 3},
			want: `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` +
				`{"type":"split","dir":"col","sizes":[0.75,0.25],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":2,"minified":false}]},` +
				`{"type":"pane","terminal_id":3,"minified":false}]}`,
		},
		{
			name:        "a homeless Terminal is appended to a single pane tree",
			stored:      `{"type":"pane","terminal_id":1}`,
			terminalIDs: []int{1, 2},
			want:        twoPanesInARow,
		},
		{
			name:        "all ids pruned, then rebuilt from the live Terminals",
			stored:      twoPanesInARow,
			terminalIDs: []int{5, 6},
			want: `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` +
				`{"type":"pane","terminal_id":5,"minified":false},{"type":"pane","terminal_id":6,"minified":false}]}`,
		},
		{
			name:        "a corrupt stored tree falls back to the live Terminals",
			stored:      `{"type":"bogus"}`,
			terminalIDs: []int{9},
			want:        `{"type":"pane","terminal_id":9,"minified":false}`,
		},
		{
			name:        "stored text that is no JSON falls back to the live Terminals",
			stored:      `{"type":`,
			terminalIDs: []int{9},
			want:        `{"type":"pane","terminal_id":9,"minified":false}`,
		},
		{
			name: "pruned sizes are renormalised to sum 1",
			stored: `{"type":"split","dir":"row","sizes":[0.125,0.5,0.375],"children":[` +
				`{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2},{"type":"pane","terminal_id":3}]}`,
			terminalIDs: []int{1, 3},
			want: `{"type":"split","dir":"row","sizes":[0.25,0.75],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":3,"minified":false}]}`,
		},
		{
			name: "an untouched split keeps its sizes as stored",
			stored: `{"type":"split","dir":"col","sizes":[3,1],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":2,"minified":false}]}`,
			terminalIDs: []int{1, 2},
			want: `{"type":"split","dir":"col","sizes":[3,1],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":false},{"type":"pane","terminal_id":2,"minified":false}]}`,
		},
		{
			name: "the minified flag survives",
			stored: `{"type":"split","dir":"row","sizes":[0.4,0.6],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":true},{"type":"pane","terminal_id":2,"minified":false}]}`,
			terminalIDs: []int{1, 2},
			want: `{"type":"split","dir":"row","sizes":[0.4,0.6],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":true},{"type":"pane","terminal_id":2,"minified":false}]}`,
		},
		{
			name:        "a wholly minified tree is left alone",
			stored:      twoMinifiedPanes,
			terminalIDs: []int{1, 2},
			want:        twoMinifiedPanes,
		},
		{
			name:        "pruning a dead minified pane keeps the survivor minified",
			stored:      twoMinifiedPanes,
			terminalIDs: []int{2},
			want:        `{"type":"pane","terminal_id":2,"minified":true}`,
		},
		{
			name:        "an appended Terminal is born visible",
			stored:      `{"type":"pane","terminal_id":1,"minified":true}`,
			terminalIDs: []int{1, 2},
			want: `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[` +
				`{"type":"pane","terminal_id":1,"minified":true},{"type":"pane","terminal_id":2,"minified":false}]}`,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := reconciled(t, testCase.stored, testCase.terminalIDs...)

			if got != testCase.want {
				t.Fatalf("Reconcile(%s, %v)\n got %s\nwant %s", testCase.stored, testCase.terminalIDs, got, testCase.want)
			}
		})
	}
}

func TestReconcilingAReconciledLayoutChangesNothing(t *testing.T) {
	once := reconciled(t, `{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`, 1, 2, 3)

	twice := reconciled(t, once, 1, 2, 3)

	if once != twice {
		t.Fatalf("second pass changed the layout:\n once %s\ntwice %s", once, twice)
	}
}

func TestParseRefusesWhatIsNoLayout(t *testing.T) {
	cases := []struct {
		given string
		want  string
	}{
		{`{}`, "a layout node needs the type pane or split"},
		{`[]`, "a layout node is an object"},
		{`{"type":"bogus"}`, "a layout node needs the type pane or split"},
		{`{"type":"pane"}`, "a pane needs an integer terminal_id"},
		{`{"type":"pane","terminal_id":"1"}`, "a pane needs an integer terminal_id"},
		{`{"type":"pane","terminal_id":1.5}`, "a pane needs an integer terminal_id"},
		{`{"type":"pane","terminal_id":1,"minified":"yes"}`, "minified is true or false"},
		{`{"type":"split","dir":"diagonal","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`, "a split needs the dir row or col"},
		{`{"type":"split","dir":"row","sizes":[1],"children":[{"type":"pane","terminal_id":1}]}`, "a split needs at least two children"},
		{`{"type":"split","dir":"row","sizes":[1],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`, "sizes must have one entry per child"},
		{`{"type":"split","dir":"row","sizes":[1,0],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`, "sizes must be positive"},
		{`{"type":"split","dir":"row","sizes":["a","b"],"children":[{"type":"pane","terminal_id":1},{"type":"pane","terminal_id":2}]}`, "sizes is a list of numbers"},
		{`{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":1},{"type":"bogus"}]}`, "a layout node needs the type pane or split"},
	}
	for _, testCase := range cases {
		node, err := layout.Parse([]byte(testCase.given))

		var refusal layout.InvalidError
		if node != nil || !errors.As(err, &refusal) || refusal.Reason != testCase.want {
			t.Errorf("Parse(%s) = %v, %v; want the refusal %q", testCase.given, node, err, testCase.want)
		}
	}
}

func TestPaneIDsAreListedInTreeOrder(t *testing.T) {
	node, err := layout.Parse([]byte(`{"type":"split","dir":"row","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":7},` +
		`{"type":"split","dir":"col","sizes":[0.5,0.5],"children":[{"type":"pane","terminal_id":3},{"type":"pane","terminal_id":5}]}]}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := node.PaneIDs()

	if want := []int{7, 3, 5}; !slices.Equal(got, want) {
		t.Fatalf("PaneIDs() = %v; want %v", got, want)
	}
}
