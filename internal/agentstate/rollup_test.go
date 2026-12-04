package agentstate_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/agentstate"
)

func TestRollUpShowsTheMostUrgentStateOfAProject(t *testing.T) {
	cases := []struct {
		name      string
		terminals []agentstate.Shown
		want      agentstate.Shown
	}{
		{"no terminals", nil, agentstate.None},
		{"none, none", []agentstate.Shown{agentstate.None, agentstate.None}, agentstate.None},
		{"idle, none", []agentstate.Shown{agentstate.Idle, agentstate.None}, agentstate.Idle},
		{"idle, working", []agentstate.Shown{agentstate.Idle, agentstate.Working}, agentstate.Working},
		{
			"working, blocked, idle",
			[]agentstate.Shown{agentstate.Working, agentstate.Blocked, agentstate.Idle},
			agentstate.Blocked,
		},
		{"blocked, none", []agentstate.Shown{agentstate.Blocked, agentstate.None}, agentstate.Blocked},
		{"none, idle", []agentstate.Shown{agentstate.None, agentstate.Idle}, agentstate.Idle},
		{"working, idle", []agentstate.Shown{agentstate.Working, agentstate.Idle}, agentstate.Working},
		{"an unknown value takes no part", []agentstate.Shown{agentstate.Shown("flying"), agentstate.Idle}, agentstate.Idle},
		{"only an unknown value", []agentstate.Shown{agentstate.Shown("flying")}, agentstate.None},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := agentstate.RollUp(testCase.terminals); got != testCase.want {
				t.Errorf("RollUp(%q) = %q, want %q", testCase.terminals, got, testCase.want)
			}
		})
	}
}

func TestPackageDependsOnlyOnTheParserInsideTheModule(t *testing.T) {
	const modulePath = "github.com/sspross/customcode-go"
	output, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	allowed := map[string]bool{
		modulePath + "/internal/agentstate": true,
		modulePath + "/internal/osc7501":    true,
	}
	for _, dependency := range strings.Fields(string(output)) {
		if strings.Contains(dependency, ".") && !allowed[dependency] {
			t.Errorf("agentstate depends on %s", dependency)
		}
	}
}
