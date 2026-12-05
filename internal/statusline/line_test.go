package statusline_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/statusline"
)

func TestTheLineStartsWithAGreenMarkWhileTheReporterReports(t *testing.T) {
	if got, want := statusline.Line([]byte(claudeCodePayload), "/home/dev", true), "\x1b[38;5;40m◧\x1b[0m · claude-opus-4-8 · 42% · app"; got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
	if got, want := statusline.Line([]byte("not json at all"), "/home/dev", true), "\x1b[38;5;40m◧\x1b[0m · 0% · ."; got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
}

func TestTheLineCarriesNoMarkAndNoColourOutsideCustomcode(t *testing.T) {
	if got, want := statusline.Line([]byte(claudeCodePayload), "/home/dev", false), "claude-opus-4-8 · 42% · app"; got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
}
