package configpath_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

func TestEveryMachineLocalFactOfEveryHarnessIsExcludedInAnyCase(t *testing.T) {
	var paths []string
	for _, each := range harness.All() {
		for _, name := range each.MachineLocalFilenames() {
			paths = append(paths, name, "skills/x/"+name)
		}
		paths = append(paths, each.MachineLocalRootFilenames...)
		for _, prefix := range each.MachineLocalDirPrefixes {
			paths = append(paths, prefix+"a", strings.TrimSuffix(prefix, "/"))
		}
		for _, suffix := range each.MachineLocalSuffixes {
			paths = append(paths, "state"+suffix, "skills/x/state"+suffix)
		}
	}
	if len(paths) < 60 {
		t.Fatalf("only %d paths were built from the Harness facts", len(paths))
	}
	for _, path := range paths {
		for _, spelled := range []string{path, strings.ToUpper(path)} {
			if !configpath.IsExcluded(spelled) {
				t.Errorf("IsExcluded(%q) = false, want true", spelled)
			}
		}
	}
}
