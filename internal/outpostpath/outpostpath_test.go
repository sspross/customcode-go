package outpostpath_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/outpostpath"
)

func TestTheOutpostBinaryLivesInTheOutpostDirectoryOfTheHome(t *testing.T) {
	if got, want := outpostpath.Binary("/home/dev"), "/home/dev/.customcode/outpost/outpost"; got != want {
		t.Errorf("Binary = %q, want %q", got, want)
	}
	if got, want := outpostpath.Directory("/home/dev"), "/home/dev/.customcode/outpost"; got != want {
		t.Errorf("Directory = %q, want %q", got, want)
	}
	if outpostpath.BinaryTilde != "~/.customcode/outpost/outpost" {
		t.Errorf("BinaryTilde = %q", outpostpath.BinaryTilde)
	}
}

func TestTheReporterCommandRunsTheOutpostBinaryForOneHarness(t *testing.T) {
	if got, want := outpostpath.ReporterCommand("claude"), "~/.customcode/outpost/outpost statusline --harness claude"; got != want {
		t.Errorf("ReporterCommand(claude) = %q, want %q", got, want)
	}
	if got, want := outpostpath.ReporterCommand("antigravity"), "~/.customcode/outpost/outpost statusline --harness antigravity"; got != want {
		t.Errorf("ReporterCommand(antigravity) = %q, want %q", got, want)
	}
	if outpostpath.ReporterSubcommand != "statusline" || outpostpath.ReporterHarnessFlag != "harness" {
		t.Errorf("subcommand %q, flag %q", outpostpath.ReporterSubcommand, outpostpath.ReporterHarnessFlag)
	}
}
