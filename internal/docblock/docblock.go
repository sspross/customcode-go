package docblock

import (
	"errors"
	"fmt"
	"strings"
)

var ErrMarkers = errors.New("the page needs the start marker followed by the end marker, each on its own line")

func Replace(page, name, body string) (string, error) {
	startMarker := "<!-- " + name + ":start -->\n"
	endMarker := "<!-- " + name + ":end -->\n"
	before, rest, found := strings.Cut(page, startMarker)
	if !found {
		return "", fmt.Errorf("block %s: %w", name, ErrMarkers)
	}
	endIndex := strings.Index(rest, endMarker)
	if endIndex < 0 {
		return "", fmt.Errorf("block %s: %w", name, ErrMarkers)
	}
	return before + startMarker + body + rest[endIndex:], nil
}
