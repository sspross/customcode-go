package safename

import (
	"regexp"
	"strings"
)

const maxStemLength = 80

const fallbackStem = "file"

var unsafeRun = regexp.MustCompile(`[^a-z0-9._-]+`)

func Basename(original string) string {
	basename := original[strings.LastIndexAny(original, `/\`)+1:]
	stem, extension := splitExtension(basename)
	safeStem := sanitizeComponent(stem)
	if len(safeStem) > maxStemLength {
		safeStem = safeStem[:maxStemLength]
	}
	safeStem = strings.Trim(safeStem, "-")
	if safeStem == "" {
		safeStem = fallbackStem
	}
	safeExtension := sanitizeComponent(extension)
	if safeExtension == "" {
		return safeStem
	}
	return safeStem + "." + safeExtension
}

func splitExtension(basename string) (stem, extension string) {
	lastDot := strings.LastIndexByte(basename, '.')
	if lastDot < 0 || strings.Trim(basename[:lastDot], ".") == "" {
		return basename, ""
	}
	return basename[:lastDot], basename[lastDot+1:]
}

func sanitizeComponent(text string) string {
	collapsed := unsafeRun.ReplaceAllString(strings.ToLower(strings.ToValidUTF8(text, "-")), "-")
	return strings.Trim(collapsed, "-.")
}
