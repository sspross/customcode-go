package configpath_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/configpath"
)

func TestPathError(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"a root file", "settings.json", ""},
		{"a nested file", "skills/tdd/SKILL.md", ""},
		{"a dotfile", ".gitignore", ""},
		{"three dots are a name", "notes/.../a", ""},
		{"a name containing hash", "hash.txt", ""},
		{"hash below the root", "skills/tdd/hash", ""},
		{"exactly 500 characters", strings.Repeat("a", 500), ""},
		{"500 characters of several bytes each", strings.Repeat("ä", 500), ""},
		{"empty", "", "path is empty"},
		{"a NUL byte", "a\x00b", "path contains a NUL byte"},
		{"a backslash", `skills\tdd\SKILL.md`, "path contains a backslash; the payload is posix-separated"},
		{"absolute", "/etc/passwd", "path is absolute"},
		{"an empty segment", "skills//SKILL.md", "path contains an empty, '.' or '..' segment"},
		{"a trailing slash", "skills/tdd/", "path contains an empty, '.' or '..' segment"},
		{"a dot segment", "./settings.json", "path contains an empty, '.' or '..' segment"},
		{"a parent segment", "skills/../settings.json", "path contains an empty, '.' or '..' segment"},
		{"only a parent segment", "..", "path contains an empty, '.' or '..' segment"},
		{"501 characters", strings.Repeat("a", 501), "path is longer than 500 characters"},
		{"hash at the root", "hash", "path 'hash' at the root is reserved for the content hash"},
		{"hash at the root in another case", "Hash", "path 'hash' at the root is reserved for the content hash"},
		{"a directory named hash at the root", "hash/notes.md", "path 'hash' at the root is reserved for the content hash"},
		{"the apply manifest at the root", ".customcode-manifest.json", "path '.customcode-manifest.json' at the root is reserved for the apply manifest"},
		{"the apply manifest at the root in another case", ".Customcode-Manifest.JSON", "path '.customcode-manifest.json' at the root is reserved for the apply manifest"},
		{"a directory named like the apply manifest", ".customcode-manifest.json/a", "path '.customcode-manifest.json' at the root is reserved for the apply manifest"},
		{"the apply manifest's name below the root", "skills/tdd/.customcode-manifest.json", ""},
		{"NUL wins over backslash", "\\\x00", "path contains a NUL byte"},
		{"backslash wins over absolute", `/a\b`, "path contains a backslash; the payload is posix-separated"},
		{"absolute wins over the segment rule", "/a/../b", "path is absolute"},
		{"the segment rule wins over the length", strings.Repeat("a", 500) + "/..", "path contains an empty, '.' or '..' segment"},
		{"the length wins over the reserved name", "hash/" + strings.Repeat("a", 500), "path is longer than 500 characters"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := configpath.PathError(c.path); got != c.want {
				t.Errorf("PathError(%q) = %q, want %q", c.path, got, c.want)
			}
		})
	}
}
