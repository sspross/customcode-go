package safename_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/safename"
)

func TestBasename(t *testing.T) {
	cases := []struct {
		name     string
		original string
		want     string
	}{
		{"plain name is kept", "report.pdf", "report.pdf"},
		{"upper case is lowered", "Report.PDF", "report.pdf"},
		{"posix directories are dropped", "/etc/cron.d/../passwd", "passwd"},
		{"windows directories are dropped", `C:\Users\someone\My File (1).PDF`, "my-file-1.pdf"},
		{"mixed separators are dropped", `a/b\c/notes.txt`, "notes.txt"},
		{"trailing separator leaves nothing", "folder/", "file"},
		{"parent traversal leaves nothing", "../..", "file"},
		{"empty name", "", "file"},
		{"only dots", "...", "file"},
		{"only unsafe characters", "???", "file"},
		{"unsafe stem keeps the extension", "???.txt", "file.txt"},
		{"unsafe extension is dropped", "notes.???", "notes"},
		{"only the last dot splits", "archive.tar.gz", "archive.tar.gz"},
		{"leading dot belongs to the stem", ".bashrc", "bashrc"},
		{"leading dots before an extension", "..hidden.txt", "hidden.txt"},
		{"trailing dot", "notes.", "notes"},
		{"dots around the stem are stripped", ".-notes-..txt", "notes.txt"},
		{"a run of unsafe characters becomes one dash", "a  &&  b.txt", "a-b.txt"},
		{"dash and underscore are kept", "my_file-2.txt", "my_file-2.txt"},
		{"unsafe characters in the extension", "a.b c", "a.b-c"},
		{"shell metacharacters", "$(rm -rf ~);`id`.sh", "rm--rf-id.sh"},
		{"newline and control characters", "a\nb\x00c.txt", "a-b-c.txt"},
		{"accented letters become dashes", "Übergröße.PNG", "bergr-e.png"},
		{"non-latin stem", "日本語.txt", "file.txt"},
		{"non-latin extension", "notes.日本", "notes"},
		{"emoji", "party 🎉 plan.md", "party-plan.md"},
		{"invalid utf-8", "a\xff\xfeb.txt", "a-b.txt"},
		{"long stem is cut to 80 characters", strings.Repeat("a", 200) + ".txt", strings.Repeat("a", 80) + ".txt"},
		{"dash left by the cut is stripped", strings.Repeat("a", 79) + " b.txt", strings.Repeat("a", 79) + ".txt"},
		{"stem of exactly 80 characters is kept", strings.Repeat("a", 80), strings.Repeat("a", 80)},
		{"long multi-byte stem", strings.Repeat("é", 200) + "x.txt", "x.txt"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := safename.Basename(testCase.original)
			if got != testCase.want {
				t.Errorf("Basename(%q) = %q, want %q", testCase.original, got, testCase.want)
			}
		})
	}
}
