package changelog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrNoSection    = errors.New("the changelog has no section for this version")
	ErrEmptySection = errors.New("the changelog section for this version has no text")
)

var linkDefinition = regexp.MustCompile(`^\[[^\]]+\]:\s`)

func Section(text, version string) (string, error) {
	if version == "" {
		return "", fmt.Errorf("%w: no version given", ErrNoSection)
	}
	heading := "## [" + version + "]"
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	start := -1
	for index, line := range lines {
		if line == heading || strings.HasPrefix(line, heading+" ") {
			start = index + 1
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("%w: %q", ErrNoSection, version)
	}
	end := len(lines)
	for index := start; index < len(lines); index++ {
		if strings.HasPrefix(lines[index], "## ") || linkDefinition.MatchString(lines[index]) {
			end = index
			break
		}
	}
	section := strings.TrimSpace(strings.Join(lines[start:end], "\n"))
	if section == "" {
		return "", fmt.Errorf("%w: %q", ErrEmptySection, version)
	}
	return section + "\n", nil
}
