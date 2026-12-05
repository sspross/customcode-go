package upgradefreeze

import (
	"embed"
	"fmt"
	"io/fs"
	"testing"
)

const (
	Document = "docs/architecture/outpost-protocol.md"
	Reason   = "This is part of the upgrade wire, which is frozen for good (" + Document + `, "Frozen for good"): ` +
		"an Outpost of any older version must stay able to fetch and install the current one, " +
		"and the Outposts that depend on these bytes are already installed. " +
		"Change the code back; never change a file in internal/upgradefreeze/frozen."

	directory = "frozen"
)

//go:embed frozen
var files embed.FS

func File(t testing.TB, name string) []byte {
	t.Helper()
	content, err := files.ReadFile(directory + "/" + name)
	if err != nil {
		t.Fatalf("read the frozen file %s: %v", name, err)
	}
	return content
}

func FileNames(t testing.TB) []string {
	t.Helper()
	entries, err := fs.ReadDir(files, directory)
	if err != nil {
		t.Fatalf("list the frozen files: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func Violated(t testing.TB, format string, arguments ...any) {
	t.Helper()
	t.Errorf("%s\n%s", fmt.Sprintf(format, arguments...), Reason)
}
