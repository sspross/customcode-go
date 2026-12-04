package configstore

import (
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/harness"
)

const sharedSectionLabel = "Shared"

func IsSection(section string) bool {
	return slices.Contains(harness.Sections(), section)
}

func SectionLabel(section string) string {
	if section == harness.SharedSection {
		return sharedSectionLabel
	}
	if owner, found := harness.ByKey(section); found {
		return owner.Label + " only"
	}
	return section
}

func sectionsPhrase(sections []string) string {
	labels := make([]string, 0, len(sections))
	for _, section := range sections {
		labels = append(labels, SectionLabel(section))
	}
	if len(labels) == 1 {
		return "the " + labels[0] + " section"
	}
	last := len(labels) - 1
	return "the " + strings.Join(labels[:last], ", ") + " and " + labels[last] + " sections"
}
