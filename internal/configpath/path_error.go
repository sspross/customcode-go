package configpath

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	MaxPathLength    = 500
	ReservedRootName = "hash"
)

func isForbiddenSegment(segment string) bool {
	return segment == "" || segment == "." || segment == ".."
}

func PathError(path string) string {
	if path == "" {
		return "path is empty"
	}
	if strings.ContainsRune(path, 0) {
		return "path contains a NUL byte"
	}
	if strings.Contains(path, `\`) {
		return "path contains a backslash; the payload is posix-separated"
	}
	if strings.HasPrefix(path, "/") {
		return "path is absolute"
	}
	segments := strings.Split(path, "/")
	for _, segment := range segments {
		if isForbiddenSegment(segment) {
			return "path contains an empty, '.' or '..' segment"
		}
	}
	if utf8.RuneCountInString(path) > MaxPathLength {
		return fmt.Sprintf("path is longer than %d characters", MaxPathLength)
	}
	if fold(segments[0]) == fold(ReservedRootName) {
		return fmt.Sprintf("path '%s' at the root is reserved for the content hash", ReservedRootName)
	}
	if fold(segments[0]) == fold(outpostpath.ManifestFilename) {
		return fmt.Sprintf("path '%s' at the root is reserved for the apply manifest", outpostpath.ManifestFilename)
	}
	return ""
}
