package configpath

import (
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/harness"
)

const (
	pythonCacheDirName     = "__pycache__"
	compiledPythonSuffix   = ".pyc"
	directoryPrefixTrailer = "/"
)

var (
	machineLocalNamesFolded     = foldAll(harness.MachineLocalFilenames())
	machineLocalRootNamesFolded = foldAll(harness.MachineLocalRootFilenames())
	machineLocalSuffixesFolded  = foldAll(harness.MachineLocalSuffixes())
	machineLocalDirsFolded      = foldAll(harness.MachineLocalDirPrefixes())
)

func hasAnySuffix(text string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool {
		return strings.HasSuffix(text, suffix)
	})
}

func HasExcludedSegment(path string) bool {
	segments := strings.Split(path, "/")
	for _, segment := range segments {
		if segment == pythonCacheDirName {
			return true
		}
		folded := fold(segment)
		if slices.Contains(machineLocalNamesFolded, folded) {
			return true
		}
		if hasAnySuffix(folded, machineLocalSuffixesFolded) {
			return true
		}
	}
	return strings.HasSuffix(segments[len(segments)-1], compiledPythonSuffix)
}

func IsExcluded(path string) bool {
	if HasExcludedSegment(path) {
		return true
	}
	folded := fold(path)
	firstSegment, _, _ := strings.Cut(folded, "/")
	if slices.Contains(machineLocalRootNamesFolded, firstSegment) {
		return true
	}
	for _, prefix := range machineLocalDirsFolded {
		if strings.HasPrefix(folded, prefix) || folded == strings.TrimSuffix(prefix, directoryPrefixTrailer) {
			return true
		}
	}
	return false
}
