package editortunnel_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/editortunnel"
)

func TestTheTunnelNameOfAMachine(t *testing.T) {
	for _, row := range []struct {
		rule        string
		machineName string
		machineID   int
		otherNames  []string
		heldNames   []string
		want        string
	}{
		{"the prefix plus the slugged name", "My Build Box", 3, nil, nil, "cc-my-build-box"},
		{"runs of punctuation collapse, the ends are trimmed", "  Atlas -- (v2)! ", 1, nil, nil, "cc-atlas-v2"},
		{"a long name is cut to twenty characters", "a very long machine name indeed", 1, nil, nil, "cc-a-very-long-machi"},
		{"the cut leaves no hyphen dangling", "abcdefghijklmnop q", 1, nil, nil, "cc-abcdefghijklmnop"},
		{"no collision keeps the plain form", "atlas", 1, []string{"beta", "gamma"}, nil, "cc-atlas"},
		{"a Machine slugging alike gets the id", "Atlas", 1, []string{"atlas!"}, nil, "cc-atlas-1"},
		{"and so does the other one", "atlas!", 2, []string{"Atlas"}, nil, "cc-atlas-2"},
		{"a collision after the cut makes room for the id", "my very long machine name one", 7,
			[]string{"my very long machine name two"}, nil, "cc-my-very-long-ma-7"},
		{"a held base name is a collision", "atlas", 4, nil, []string{"cc-atlas"}, "cc-atlas-4"},
		{"an empty slug falls back to the id", "!!!", 9, nil, nil, "cc-9"},
		{"a slug imitating a held tiebroken name is tiebroken itself", "Atlas-2", 3,
			[]string{"atlas", "atlas!"}, []string{"cc-atlas-2"}, "cc-atlas-2-3"},
		{"a held tiebroken name falls through to an ordinal", "atlas", 3,
			[]string{"Atlas", "atlas-3", "3"}, []string{"cc-atlas-3", "cc-3"}, "cc-atlas-3-2"},
		{"and to the next ordinal", "atlas", 3, []string{"Atlas"}, []string{"cc-atlas-3", "cc-3", "cc-atlas-3-2"}, "cc-atlas-3-3"},
		{"an empty slug never takes a held fallback", "!!!", 9, nil, []string{"cc-9", "cc-9-2"}, "cc-9-3"},
		{"an ordinal makes room within the limit", "my very long machine name one", 7,
			[]string{"my very long machine name two"}, []string{"cc-my-very-long-ma-7"}, "cc-my-very-long-7-2"},
		{"an id too long for any slug stands alone", "atlas", 123456789012345678, []string{"Atlas"}, nil, "cc-123456789012345678"},
	} {
		got := editortunnel.Name(row.machineName, row.machineID, row.otherNames, row.heldNames)
		if got != row.want {
			t.Errorf("%s: Name(%q, %d, %v, %v) = %q, want %q", row.rule, row.machineName, row.machineID, row.otherNames, row.heldNames, got, row.want)
		}
	}
}

func TestEveryTunnelNameFitsTheLimitAndTheAlphabetAndIsNotHeld(t *testing.T) {
	allowed := regexp.MustCompile(`^cc-[a-z0-9]+(-[a-z0-9]+)*$`)
	machineNames := []string{"", "-", "Ünïcode Böx", "UPPER_lower.123", "a", "---a---b---", "0123456789012345678901234567890", "日本語", "x y z x y z x y z x y z"}
	held := []string{"cc-a", "cc-a-1", "cc-1", "cc-1-2", "cc-0123456789012345", "cc-x-y-z-x-y-z-x-y-z"}
	for _, machineName := range machineNames {
		for _, machineID := range []int{1, 42, 999999} {
			got := editortunnel.Name(machineName, machineID, machineNames, held)
			if len(got) > editortunnel.NameMaxLength || !allowed.MatchString(got) || slices.Contains(held, got) {
				t.Errorf("Name(%q, %d) = %q: over %d characters, outside the alphabet or held", machineName, machineID, got, editortunnel.NameMaxLength)
			}
		}
	}
}
