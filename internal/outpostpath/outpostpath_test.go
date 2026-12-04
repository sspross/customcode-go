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
