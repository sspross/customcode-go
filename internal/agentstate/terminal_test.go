package agentstate_test

import (
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/agentstate"
	"github.com/sspross/customcode-go/internal/osc7501"
)

type step struct {
	name  string
	apply func(terminal *agentstate.Terminal) (agentstate.Shown, bool)
}

func query() step {
	return step{name: "Q", apply: func(terminal *agentstate.Terminal) (agentstate.Shown, bool) {
		return terminal.Apply(osc7501.Event{Kind: osc7501.Query})
	}}
}

func root(state osc7501.State) step {
	return step{name: "R(" + string(state) + ")", apply: func(terminal *agentstate.Terminal) (agentstate.Shown, bool) {
		return terminal.Apply(osc7501.Event{Kind: osc7501.RootReport, State: state})
	}}
}

func child(state osc7501.State) step {
	return step{name: "C(" + string(state) + ")", apply: func(terminal *agentstate.Terminal) (agentstate.Shown, bool) {
		return terminal.Apply(osc7501.Event{Kind: osc7501.ChildReport, State: state})
	}}
}

func reporterEnded() step {
	return step{name: "exit", apply: func(terminal *agentstate.Terminal) (agentstate.Shown, bool) {
		return terminal.ReporterEnded()
	}}
}

func TestTerminalShowsTheStateOfEachScenario(t *testing.T) {
	scenarios := []struct {
		name        string
		steps       []step
		shownAfter  []agentstate.Shown
		changesSent []agentstate.Shown
	}{
		{
			name: "80 Claude Code session",
			steps: []step{
				query(), root(osc7501.StateIdle), root(osc7501.StateWorking), root(osc7501.StateBlocked),
				root(osc7501.StateWorking), root(osc7501.StateDone), root(osc7501.StateClear),
			},
			shownAfter: []agentstate.Shown{
				agentstate.None, agentstate.Idle, agentstate.Working, agentstate.Blocked,
				agentstate.Working, agentstate.Idle, agentstate.None,
			},
			changesSent: []agentstate.Shown{
				agentstate.Idle, agentstate.Working, agentstate.Blocked,
				agentstate.Working, agentstate.Idle, agentstate.None,
			},
		},
		{
			name:        "81 Claude Code trust prompt",
			steps:       []step{query(), root(osc7501.StateBlocked), root(osc7501.StateClear), root(osc7501.StateIdle)},
			shownAfter:  []agentstate.Shown{agentstate.None, agentstate.Blocked, agentstate.None, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Blocked, agentstate.None, agentstate.Idle},
		},
		{
			name:        "82 Codex start",
			steps:       []step{root(osc7501.StateIdle), root(osc7501.StateWorking), root(osc7501.StateIdle)},
			shownAfter:  []agentstate.Shown{agentstate.Idle, agentstate.Working, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Idle, agentstate.Working, agentstate.Idle},
		},
		{
			name:        "83 Antigravity start",
			steps:       []step{query(), root(osc7501.StateBlocked), root(osc7501.StateIdle)},
			shownAfter:  []agentstate.Shown{agentstate.None, agentstate.Blocked, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Blocked, agentstate.Idle},
		},
		{
			name:        "84 Antigravity clean exit",
			steps:       []step{root(osc7501.StateIdle), reporterEnded()},
			shownAfter:  []agentstate.Shown{agentstate.Idle, agentstate.None},
			changesSent: []agentstate.Shown{agentstate.Idle, agentstate.None},
		},
		{
			name:        "85 killed mid-turn",
			steps:       []step{root(osc7501.StateWorking), reporterEnded()},
			shownAfter:  []agentstate.Shown{agentstate.Working, agentstate.None},
			changesSent: []agentstate.Shown{agentstate.Working, agentstate.None},
		},
		{
			name: "86 Pi trust prompt",
			steps: []step{
				query(), root(osc7501.StateBlocked), root(osc7501.StateClear), query(), root(osc7501.StateIdle),
			},
			shownAfter: []agentstate.Shown{
				agentstate.None, agentstate.Blocked, agentstate.None, agentstate.None, agentstate.Idle,
			},
			changesSent: []agentstate.Shown{agentstate.Blocked, agentstate.None, agentstate.Idle},
		},
		{
			name:        "87 Pi failed turn",
			steps:       []step{root(osc7501.StateWorking), root(osc7501.StateError)},
			shownAfter:  []agentstate.Shown{agentstate.Working, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Working, agentstate.Idle},
		},
		{
			name: "88 opencode turn",
			steps: []step{
				root(osc7501.StateWorking), child(osc7501.StateWorking),
				root(osc7501.StateBlocked), child(osc7501.StateBlocked),
				root(osc7501.StateWorking), child(osc7501.StateWorking),
				root(osc7501.StateIdle), child(osc7501.StateClear),
			},
			shownAfter: []agentstate.Shown{
				agentstate.Working, agentstate.Working, agentstate.Blocked, agentstate.Blocked,
				agentstate.Working, agentstate.Working, agentstate.Idle, agentstate.Idle,
			},
			changesSent: []agentstate.Shown{
				agentstate.Working, agentstate.Blocked, agentstate.Working, agentstate.Idle,
			},
		},
		{
			name:        "89 child clear does not clear the root",
			steps:       []step{root(osc7501.StateWorking), child(osc7501.StateClear)},
			shownAfter:  []agentstate.Shown{agentstate.Working, agentstate.Working},
			changesSent: []agentstate.Shown{agentstate.Working},
		},
		{
			name:        "90 Codex startup dialog",
			steps:       []step{child(osc7501.StateBlocked), child(osc7501.StateClear), root(osc7501.StateIdle)},
			shownAfter:  []agentstate.Shown{agentstate.None, agentstate.None, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Idle},
		},
		{
			name:        "91 shell ends",
			steps:       []step{root(osc7501.StateWorking), reporterEnded()},
			shownAfter:  []agentstate.Shown{agentstate.Working, agentstate.None},
			changesSent: []agentstate.Shown{agentstate.Working, agentstate.None},
		},
		{
			name:        "93 second Harness in the same shell",
			steps:       []step{root(osc7501.StateDone), reporterEnded(), root(osc7501.StateIdle)},
			shownAfter:  []agentstate.Shown{agentstate.Idle, agentstate.None, agentstate.Idle},
			changesSent: []agentstate.Shown{agentstate.Idle, agentstate.None, agentstate.Idle},
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			terminal := &agentstate.Terminal{}
			var shownAfter, changesSent []agentstate.Shown
			for _, step := range scenario.steps {
				shown, changed := step.apply(terminal)
				if shown != terminal.Shown() {
					t.Errorf("%s returned %q but the terminal shows %q", step.name, shown, terminal.Shown())
				}
				shownAfter = append(shownAfter, shown)
				if changed {
					changesSent = append(changesSent, shown)
				}
			}
			if !slices.Equal(shownAfter, scenario.shownAfter) {
				t.Errorf("shown after each step = %q, want %q", shownAfter, scenario.shownAfter)
			}
			if !slices.Equal(changesSent, scenario.changesSent) {
				t.Errorf("changes = %q, want %q", changesSent, scenario.changesSent)
			}
		})
	}
}

func TestPlainShellShowsNone(t *testing.T) {
	terminal := &agentstate.Terminal{}
	if terminal.Shown() != agentstate.None {
		t.Fatalf("a terminal without events shows %q, want none", terminal.Shown())
	}
	if shown, changed := terminal.ReporterEnded(); shown != agentstate.None || changed {
		t.Fatalf("ReporterEnded on a plain shell = %q, %v; want none and no change", shown, changed)
	}
}

func TestUnknownStateFromTheByteStreamKeepsTheLast(t *testing.T) {
	terminal := &agentstate.Terminal{}
	parser := &osc7501.Parser{}
	var changesSent []agentstate.Shown
	for _, chunk := range []string{
		"\x1b]7501;state=working:app=x\x07",
		"\x1b]7501;state=flying:app=x\x07",
	} {
		for _, event := range parser.Feed([]byte(chunk)) {
			if shown, changed := terminal.Apply(event); changed {
				changesSent = append(changesSent, shown)
			}
		}
	}
	if terminal.Shown() != agentstate.Working {
		t.Errorf("shown = %q, want working", terminal.Shown())
	}
	if !slices.Equal(changesSent, []agentstate.Shown{agentstate.Working}) {
		t.Errorf("changes = %q, want one change to working", changesSent)
	}
}

func TestRootReportWithAnUnknownStateKeepsTheLast(t *testing.T) {
	terminal := &agentstate.Terminal{}
	terminal.Apply(osc7501.Event{Kind: osc7501.RootReport, State: osc7501.StateBlocked})
	shown, changed := terminal.Apply(osc7501.Event{Kind: osc7501.RootReport, State: osc7501.State("flying")})
	if shown != agentstate.Blocked || changed {
		t.Fatalf("Apply = %q, %v; want blocked and no change", shown, changed)
	}
}

func TestShownStatesCarryTheirWireValues(t *testing.T) {
	wireValues := map[agentstate.Shown]string{
		agentstate.None:    "none",
		agentstate.Idle:    "idle",
		agentstate.Working: "working",
		agentstate.Blocked: "blocked",
	}
	for shown, want := range wireValues {
		if string(shown) != want {
			t.Errorf("wire value = %q, want %q", string(shown), want)
		}
	}
}
