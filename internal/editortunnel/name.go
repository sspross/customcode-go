package editortunnel

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	NameMaxLength = 20
	namePrefix    = "cc-"
)

var outsideTheSlugAlphabet = regexp.MustCompile(`[^a-z0-9]+`)

func slugOf(machineName string) string {
	return strings.Trim(outsideTheSlugAlphabet.ReplaceAllString(strings.ToLower(machineName), "-"), "-")
}

func fitted(slug string, budget int) string {
	if budget < 0 {
		budget = 0
	}
	if len(slug) > budget {
		slug = slug[:budget]
	}
	return strings.TrimRight(slug, "-")
}

func baseNameOf(machineName string) string {
	return namePrefix + fitted(slugOf(machineName), NameMaxLength-len(namePrefix))
}

func tiebrokenName(slug string, machineID, ordinal int) string {
	tiebreaker := strconv.Itoa(machineID)
	if ordinal > 1 {
		tiebreaker += "-" + strconv.Itoa(ordinal)
	}
	shortened := fitted(slug, NameMaxLength-len(namePrefix)-len(tiebreaker)-1)
	if shortened == "" {
		return namePrefix + tiebreaker
	}
	return namePrefix + shortened + "-" + tiebreaker
}

func Name(machineName string, machineID int, otherMachineNames, heldTunnelNames []string) string {
	slug := slugOf(machineName)
	base := baseNameOf(machineName)
	collides := slices.Contains(heldTunnelNames, base) ||
		slices.ContainsFunc(otherMachineNames, func(other string) bool { return baseNameOf(other) == base })
	if slug != "" && !collides {
		return base
	}
	for ordinal := 1; ; ordinal++ {
		if candidate := tiebrokenName(slug, machineID, ordinal); !slices.Contains(heldTunnelNames, candidate) {
			return candidate
		}
	}
}
