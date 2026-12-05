package skillimport

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	frontmatterFence     = "---"
	maxDescriptionChars  = 300
	metadataKey          = "metadata"
	nameKey              = "name"
	descriptionKey       = "description"
	frontmatterQuoteCuts = "\"'"
)

var internalFlagPattern = regexp.MustCompile(`\binternal\s*:\s*true\b`)

func frontmatterLines(skillFile string) []string {
	if !strings.HasPrefix(skillFile, frontmatterFence) {
		return nil
	}
	_, rest, _ := strings.Cut(skillFile, "\n")
	body, _, _ := strings.Cut(rest, "\n"+frontmatterFence)
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	if body == "" {
		return nil
	}
	return strings.Split(body, "\n")
}

func isIndented(line string) bool {
	return line != strings.TrimLeftFunc(line, unicode.IsSpace)
}

func frontmatterValue(skillFile, key string) string {
	for _, line := range frontmatterLines(skillFile) {
		if isIndented(line) {
			continue
		}
		candidate, value, hasColon := strings.Cut(line, ":")
		if hasColon && strings.TrimSpace(candidate) == key {
			return strings.Trim(strings.TrimSpace(value), frontmatterQuoteCuts)
		}
	}
	return ""
}

func description(skillFile string) string {
	characters := []rune(frontmatterValue(skillFile, descriptionKey))
	if len(characters) > maxDescriptionChars {
		characters = characters[:maxDescriptionChars]
	}
	return string(characters)
}

func isInternal(skillFile string) bool {
	lines := frontmatterLines(skillFile)
	for index, line := range lines {
		key, value, hasColon := strings.Cut(line, ":")
		if !hasColon || isIndented(line) || strings.TrimSpace(key) != metadataKey {
			continue
		}
		if internalFlagPattern.MatchString(value) {
			return true
		}
		for _, nested := range lines[index+1:] {
			if strings.TrimSpace(nested) == "" {
				continue
			}
			if !isIndented(nested) {
				break
			}
			if internalFlagPattern.MatchString(nested) {
				return true
			}
		}
	}
	return false
}
