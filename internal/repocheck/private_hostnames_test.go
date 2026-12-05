package repocheck_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/repocheck"
)

func tailnetHostname() string {
	return strings.Join([]string{"laptop", "tail" + "0a1b2c", "ts", "net"}, ".")
}

func orbHostname() string {
	return strings.Join([]string{"customcode", "orb", "local"}, ".")
}

func writeFixture(t *testing.T, directory string, name string, content []byte) {
	t.Helper()
	path := filepath.Join(directory, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func privateHostnameFindings(t *testing.T, root string, paths []string) []string {
	t.Helper()
	findings, err := repocheck.PrivateHostnameFindings(root, paths)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func TestNoTrackedFileHoldsAPrivateHostname(t *testing.T) {
	root := repositoryRoot(t)
	paths, err := repocheck.TrackedFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(paths, "docs/spec.md") {
		t.Fatalf("tracked files do not include docs/spec.md: %d paths listed", len(paths))
	}

	for _, finding := range privateHostnameFindings(t, root, paths) {
		t.Errorf("private hostname at %s", finding)
	}
}

func TestATailnetHostnameIsReportedWithPathAndLine(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "docs/install.md", []byte("# Install\n\nOpen https://"+tailnetHostname()+"/ in a browser.\n"))

	got := privateHostnameFindings(t, directory, []string{"docs/install.md"})

	want := []string{"docs/install.md:3"}
	if !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestAnOrbHostnameIsReportedWithPathAndLine(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "settings.env", []byte("CUSTOMCODE_URL=http://"+orbHostname()+":8000\n"))

	got := privateHostnameFindings(t, directory, []string{"settings.env"})

	want := []string{"settings.env:1"}
	if !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestEveryMatchingLineOfEveryFileIsReported(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "a.txt", []byte(tailnetHostname()+"\nclean\n"+orbHostname()+" "+tailnetHostname()+"\n"))
	writeFixture(t, directory, "b.txt", []byte("clean\n"))
	writeFixture(t, directory, "c.txt", []byte("\n"+orbHostname()))

	got := privateHostnameFindings(t, directory, []string{"a.txt", "b.txt", "c.txt"})

	want := []string{"a.txt:1", "a.txt:3", "c.txt:2"}
	if !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestExampleHostsAndThePatternSourceTextAreNotReported(t *testing.T) {
	directory := t.TempDir()
	content := "https://customcode.example.com\nvm.example\n" +
		"tail[0-9a-f]+" + `\.ts\.net` + "\n" + `\.orb` + `\.local` + "\n" +
		"retail.ts.network\n"
	writeFixture(t, directory, "notes.md", []byte(content))

	got := privateHostnameFindings(t, directory, []string{"notes.md"})

	if len(got) != 0 {
		t.Errorf("findings %q, want none", got)
	}
}

func TestABinaryFileIsReadWithoutFailingAndStillSearched(t *testing.T) {
	directory := t.TempDir()
	binaryContent := []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', '\n', 0x00, 0xc3, 0x28, '\n'}
	writeFixture(t, directory, "clean.png", binaryContent)
	writeFixture(t, directory, "dirty.png", append(slices.Clone(binaryContent), []byte(orbHostname())...))

	got := privateHostnameFindings(t, directory, []string{"clean.png", "dirty.png"})

	want := []string{"dirty.png:3"}
	if !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestATrackedPathThatIsNoRegularFileIsSkipped(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "submodule"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := privateHostnameFindings(t, directory, []string{"deleted.txt", "submodule"})

	if len(got) != 0 {
		t.Errorf("findings %q, want none", got)
	}
}
