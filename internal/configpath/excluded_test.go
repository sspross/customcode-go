package configpath_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/configpath"
)

func TestIsExcluded(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"a settings file", "settings.json", false},
		{"a skill file", "skills/tdd/SKILL.md", false},
		{"a name that only contains a login filename", "my-auth.json", false},
		{"a name that only starts with a login filename", "auth.json.bak", false},
		{"a suffix in the middle of a name", "notes.sqlite.md", false},
		{"a name that only starts with a directory prefix", "sessions.md", false},
		{"a directory prefix below the root", "skills/tdd/sessions/a.md", false},
		{"a file named like a directory prefix below the root", "skills/tdd/log", false},
		{"a root filename inside a skill", "skills/x/config.json", false},
		{"a root filename in a nested directory", "agents/.migrated", false},
		{"a name that only starts with a root filename", "config.json.md", false},
		{"python cache in another case", "skills/x/__PYCACHE__/a.py", false},
		{"compiled python in another case", "skills/x/a.PYC", false},
		{"a directory ending in .pyc", "skills/x.pyc/a.py", false},

		{"the Claude Code login", ".credentials.json", true},
		{"a login filename", "auth.json", true},
		{"a login filename in another case", "Auth.json", true},
		{"a login filename inside a skill", "skills/x/auth.json", true},
		{"a login filename as a directory", "auth.json/notes.md", true},
		{"a Machine-local filename", "trust.json", true},
		{"a Machine-local filename in upper case", "skills/x/HISTORY.JSONL", true},
		{"a Machine-local filename without an extension", "installation_id", true},
		{"a filename written with the long s", "tru\u017ft.json", true},
		{"a directory written with the Kelvin sign", "thread-writer-loc\u212as/a", true},
		{"a database", "state_5.sqlite", true},
		{"a database journal in another case", "foo.SQLITE-wal", true},
		{"a database inside a skill", "skills/x/data/index.sqlite-shm", true},
		{"a directory named like a database", "cache.sqlite-journal/a", true},
		{"a root filename", "config.json", true},
		{"a root filename in another case", "Config.JSON", true},
		{"a root filename as a directory", ".migrated/a", true},
		{"a directory prefix", "sessions/2026/a.jsonl", true},
		{"a directory prefix in another case", "Sessions/a.jsonl", true},
		{"a file named like a directory prefix", "sessions", true},
		{"a file named like a directory prefix in another case", "LOG", true},
		{"a dotted directory prefix", ".tmp/a", true},
		{"an Antigravity directory prefix", "projects/a/b", true},
		{"a directory written with the long s", "ſessions/a.jsonl", true},
		{"python cache", "skills/x/__pycache__/a.cpython-313.pyc", true},
		{"python cache at the root", "__pycache__/a.py", true},
		{"compiled python", "skills/x/scripts/a.pyc", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := configpath.IsExcluded(c.path); got != c.want {
				t.Errorf("IsExcluded(%q) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}

func TestHasExcludedSegmentLeavesTheRootRulesOut(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"a plain file", "SKILL.md", false},
		{"a root filename", "config.json", false},
		{"a directory prefix", "sessions/a.jsonl", false},
		{"a file named like a directory prefix", "log", false},
		{"a login filename", "scripts/Auth.json", true},
		{"a database", "data/foo.SQLITE-wal", true},
		{"python cache", "scripts/__pycache__/a.py", true},
		{"compiled python", "scripts/a.pyc", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := configpath.HasExcludedSegment(c.path); got != c.want {
				t.Errorf("HasExcludedSegment(%q) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}
