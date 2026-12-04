package harnessdoc

import (
	"strings"

	"github.com/sspross/customcode-go/internal/docblock"
	"github.com/sspross/customcode-go/internal/harness"
)

const blockName = "harness-table"

func ReplaceDocBlock(page string) (string, error) {
	return ReplaceDocBlockFor(page, harness.All())
}

func ReplaceDocBlockFor(page string, harnesses []harness.Harness) (string, error) {
	return docblock.Replace(page, blockName, Table(harnesses))
}

func Table(harnesses []harness.Harness) string {
	var table strings.Builder
	table.WriteString("| Harness | Config Dir | Skills | Instructions file | Telemetry | Agent State | Minimum version |\n")
	table.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, each := range harnesses {
		table.WriteString("| " + strings.Join([]string{
			each.Label,
			configDirOf(each),
			yesOrNo(each.ReceivesSharedSkills),
			code(each.UserInstructionsPath) + "; customcode's part: " + each.InstructionsArrival,
			yesOrNo(each.HasTelemetryReporter),
			yesOrNo(each.ReportsAgentState),
			minimumVersionOf(each),
		}, " | ") + " |\n")
	}
	return table.String()
}

func configDirOf(h harness.Harness) string {
	switch {
	case h.SpawnEnvVar != "":
		return code(h.ConfigDirTargetTilde) + ", set as " + code(h.SpawnEnvVar)
	case h.ConfigDirLinkTilde != "":
		return code(h.ConfigDirTargetTilde) + ", linked from " + code(h.ConfigDirLinkTilde)
	default:
		return code(h.ConfigDirTargetTilde)
	}
}

func minimumVersionOf(h harness.Harness) string {
	version := h.MinimumVersion
	if h.TrustPromptMinimumVersion != "" {
		version += " (" + h.TrustPromptMinimumVersion + " for the trust prompt)"
	}
	if h.MinimumIsConfirmedOnly {
		version += " (confirmed)"
	}
	return version
}

func yesOrNo(supported bool) string {
	if supported {
		return "yes"
	}
	return "no"
}

func code(text string) string {
	return "`" + text + "`"
}
