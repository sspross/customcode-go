package configpath_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/configpath"
)

const skillNameReason = "a skill's directory name becomes its '/' command, so it must be lowercase " +
	"letters, digits and hyphens, starting with a letter or a digit"

func TestSkillNameError(t *testing.T) {
	cases := []struct {
		name      string
		skillName string
		want      string
	}{
		{"lowercase letters", "tdd", ""},
		{"hyphens and digits", "code-review-2", ""},
		{"a leading digit", "2fa", ""},
		{"a single character", "a", ""},
		{"a trailing hyphen", "tdd-", ""},
		{"empty", "", "a skill's directory name cannot be empty"},
		{"upper case", "TDD", skillNameReason},
		{"an underscore", "data_science", skillNameReason},
		{"a leading hyphen", "-tdd", skillNameReason},
		{"a leading dot", ".system", skillNameReason},
		{"a dot", "tdd.v2", skillNameReason},
		{"a space", "my skill", skillNameReason},
		{"a slash", "a/b", skillNameReason},
		{"a trailing newline", "tdd\n", skillNameReason},
		{"a non-ASCII letter", "übung", skillNameReason},
		{"a non-ASCII digit", "tdd٣", skillNameReason},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := configpath.SkillNameError(c.skillName); got != c.want {
				t.Errorf("SkillNameError(%q) = %q, want %q", c.skillName, got, c.want)
			}
		})
	}
}

func TestSkillDirectoryName(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		wantName  string
		wantFound bool
	}{
		{"a skill's manifest", "skills/tdd/SKILL.md", "tdd", true},
		{"a file deep inside a skill", "skills/tdd/scripts/run.sh", "tdd", true},
		{"a name the rule would refuse is still named", "skills/Data_Science/SKILL.md", "Data_Science", true},
		{"a file directly under skills", "skills/README.md", "", false},
		{"the skills directory itself", "skills", "", false},
		{"a root file", "settings.json", "", false},
		{"skills in another case", "Skills/tdd/SKILL.md", "", false},
		{"skills below the root", "agents/skills/tdd/SKILL.md", "", false},
		{"a directory that only starts with skills", "skills-old/tdd/SKILL.md", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotName, gotFound := configpath.SkillDirectoryName(c.path)
			if gotName != c.wantName || gotFound != c.wantFound {
				t.Errorf("SkillDirectoryName(%q) = %q, %v, want %q, %v",
					c.path, gotName, gotFound, c.wantName, c.wantFound)
			}
		})
	}
}
