package configpath

import (
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/harness"
)

func IsMachineLocalFor(h harness.Harness, path string) bool {
	folded := fold(path)
	segments := strings.Split(folded, "/")
	names := foldAll(h.MachineLocalFilenames())
	suffixes := foldAll(h.MachineLocalSuffixes)
	for _, segment := range segments {
		if slices.Contains(names, segment) || hasAnySuffix(segment, suffixes) {
			return true
		}
	}
	if slices.Contains(foldAll(h.MachineLocalRootFilenames), segments[0]) {
		return true
	}
	for _, prefix := range foldAll(h.MachineLocalDirPrefixes) {
		if strings.HasPrefix(folded, prefix) || folded == strings.TrimSuffix(prefix, directoryPrefixTrailer) {
			return true
		}
	}
	return false
}
