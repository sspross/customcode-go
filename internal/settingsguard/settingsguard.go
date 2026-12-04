package settingsguard

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

var reporterInvocation = regexp.MustCompile(
	regexp.QuoteMeta(strings.TrimPrefix(outpostpath.BinaryTilde, "~")) +
		`["']*\s+` + regexp.QuoteMeta(outpostpath.ReporterSubcommand) +
		`\s+--` + regexp.QuoteMeta(outpostpath.ReporterHarnessFlag) + `(?:\s+|=)["']?([\w.-]+)`)

func harnessesReachedBy(section string) []harness.Harness {
	if section == harness.SharedSection {
		return harness.All()
	}
	if reached, known := harness.ByKey(section); known {
		return []harness.Harness{reached}
	}
	return nil
}

func ContentError(path, text, section string) string {
	for _, reached := range harnessesReachedBy(section) {
		if path != reached.SettingsPath {
			continue
		}
		if problem := settingsError(text, reached, section); problem != "" {
			return problem
		}
	}
	return ""
}

func parsedSettings(text string, owner harness.Harness) (map[string]any, string) {
	if owner.SettingsFormat == harness.SettingsFormatTOML {
		parsed := map[string]any{}
		if _, err := toml.Decode(text, &parsed); err != nil {
			return nil, fmt.Sprintf("%s must be valid TOML: %v", owner.SettingsPath, err)
		}
		return parsed, ""
	}
	var loaded any
	if err := json.Unmarshal([]byte(text), &loaded); err != nil {
		return nil, fmt.Sprintf("%s must be valid JSON: %v", owner.SettingsPath, err)
	}
	parsed, isObject := loaded.(map[string]any)
	if !isObject {
		return nil, owner.SettingsPath + " must be a JSON object."
	}
	return parsed, ""
}

func runsOnlyOwnReporter(command string, owner harness.Harness) bool {
	invocations := reporterInvocation.FindAllStringSubmatch(command, -1)
	for _, invocation := range invocations {
		if invocation[1] != owner.Key {
			return false
		}
	}
	return len(invocations) > 0
}

func labelsSharing(settingsPath string) string {
	var labels []string
	for _, each := range harness.All() {
		if each.SettingsPath == settingsPath {
			labels = append(labels, each.Label)
		}
	}
	if len(labels) < 2 {
		return strings.Join(labels, "")
	}
	return strings.Join(labels[:len(labels)-1], ", ") + " and " + labels[len(labels)-1]
}

func settingsError(text string, owner harness.Harness, section string) string {
	parsed, problem := parsedSettings(text, owner)
	if problem != "" {
		return problem
	}
	if !owner.HasTelemetryReporter {
		return ""
	}
	statusLine, isObject := parsed["statusLine"].(map[string]any)
	if !isObject {
		return fmt.Sprintf("%s must keep its statusLine object. It runs the Outpost's Telemetry reporter "+
			"for %s, and without it no %s Terminal shows Telemetry.", owner.SettingsPath, owner.Label, owner.Label)
	}
	if command, isText := statusLine["command"].(string); isText && runsOnlyOwnReporter(command, owner) {
		return ""
	}
	refusal := fmt.Sprintf("statusLine.command must run %s's own Telemetry reporter, %s (the path may also "+
		"start with $HOME or be absolute). Any other command leaves every %s Terminal without Telemetry, "+
		"or reports it through another Harness's reporter.",
		owner.Label, outpostpath.ReporterCommand(owner.Key), owner.Label)
	if section == harness.SharedSection {
		refusal += fmt.Sprintf(" A shared %s reaches %s, and no one command runs both reporters: "+
			"keep %s in each Harness's own section instead.",
			owner.SettingsPath, labelsSharing(owner.SettingsPath), owner.SettingsPath)
	}
	return refusal
}
