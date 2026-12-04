package configpath

import "strings"

const (
	SkillsPrefix  = "skills"
	SkillFilename = "SKILL.md"

	skillNameReason = "a skill's directory name becomes its '/' command, so it must be lowercase " +
		"letters, digits and hyphens, starting with a letter or a digit"
)

func isLowercaseLetterOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

func SkillNameError(name string) string {
	if name == "" {
		return "a skill's directory name cannot be empty"
	}
	if !isLowercaseLetterOrDigit(name[0]) {
		return skillNameReason
	}
	for i := 1; i < len(name); i++ {
		if !isLowercaseLetterOrDigit(name[i]) && name[i] != '-' {
			return skillNameReason
		}
	}
	return ""
}

func SkillDirectoryName(path string) (string, bool) {
	segments := strings.Split(path, "/")
	if len(segments) < 3 || segments[0] != SkillsPrefix {
		return "", false
	}
	return segments[1], true
}
