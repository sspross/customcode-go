package repocheck_test

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

type releaseBinary struct {
	name        string
	goos        string
	goarch      string
	commandPath string
}

var releaseBinaries = []releaseBinary{
	{name: "outpost-linux-amd64", goos: "linux", goarch: "amd64", commandPath: "github.com/sspross/customcode-go/cmd/outpost"},
	{name: "outpost-linux-arm64", goos: "linux", goarch: "arm64", commandPath: "github.com/sspross/customcode-go/cmd/outpost"},
	{name: "outpost-darwin-amd64", goos: "darwin", goarch: "amd64", commandPath: "github.com/sspross/customcode-go/cmd/outpost"},
	{name: "outpost-darwin-arm64", goos: "darwin", goarch: "arm64", commandPath: "github.com/sspross/customcode-go/cmd/outpost"},
	{name: "customcode-linux-amd64", goos: "linux", goarch: "amd64", commandPath: "github.com/sspross/customcode-go/cmd/customcode"},
	{name: "customcode-linux-arm64", goos: "linux", goarch: "arm64", commandPath: "github.com/sspross/customcode-go/cmd/customcode"},
	{name: "customcode-darwin-amd64", goos: "darwin", goarch: "amd64", commandPath: "github.com/sspross/customcode-go/cmd/customcode"},
	{name: "customcode-darwin-arm64", goos: "darwin", goarch: "arm64", commandPath: "github.com/sspross/customcode-go/cmd/customcode"},
}

func makeDist(t *testing.T, version string) string {
	t.Helper()
	distDirectory := t.TempDir()
	if output, err := makeDistInto(repositoryRoot(t), distDirectory, version); err != nil {
		t.Fatalf("make dist: %v\n%s", err, output)
	}
	return distDirectory
}

func makeDistInto(root, distDirectory, version string) (output []byte, err error) {
	command := exec.Command("make", "-C", root, "dist", "DIST_DIR="+distDirectory, "VERSION="+version)
	command.Env = environmentWithoutMakeVariables()
	return command.CombinedOutput()
}

func TestMakeDistWritesTheEightReleaseBinariesAndTheirChecksums(t *testing.T) {
	distDirectory := makeDist(t, "4.5.6-rc.2")

	entries, err := os.ReadDir(distDirectory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	wantNames := []string{
		"SHA256SUMS",
		"customcode-darwin-amd64",
		"customcode-darwin-arm64",
		"customcode-linux-amd64",
		"customcode-linux-arm64",
		"install.sh",
		"outpost-darwin-amd64",
		"outpost-darwin-arm64",
		"outpost-linux-amd64",
		"outpost-linux-arm64",
	}
	if !slices.Equal(names, wantNames) {
		t.Fatalf("files in the dist directory: %q, want %q", names, wantNames)
	}

	released, err := os.ReadFile(filepath.Join(distDirectory, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	checkedIn, err := os.ReadFile(filepath.Join(repositoryRoot(t), "scripts", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(released, checkedIn) {
		t.Error("install.sh in the dist directory is not scripts/install.sh")
	}

	checksums, err := os.ReadFile(filepath.Join(distDirectory, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	var wantChecksums strings.Builder
	for _, binary := range releaseBinaries {
		content, err := os.ReadFile(filepath.Join(distDirectory, binary.name))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(content)
		wantChecksums.WriteString(hex.EncodeToString(sum[:]) + "  " + binary.name + "\n")
	}
	if string(checksums) != wantChecksums.String() {
		t.Errorf("SHA256SUMS:\n%s\nwant:\n%s", checksums, wantChecksums.String())
	}
}

func TestEveryReleaseBinaryIsStaticForItsTargetAndCarriesNoVCSState(t *testing.T) {
	distDirectory := makeDist(t, "4.5.6-rc.2")

	for _, binary := range releaseBinaries {
		info, err := buildinfo.ReadFile(filepath.Join(distDirectory, binary.name))
		if err != nil {
			t.Errorf("%s: %v", binary.name, err)
			continue
		}
		if info.Path != binary.commandPath {
			t.Errorf("%s: built from %q, want %q", binary.name, info.Path, binary.commandPath)
		}
		settings := map[string]string{}
		for _, setting := range info.Settings {
			settings[setting.Key] = setting.Value
			if strings.HasPrefix(setting.Key, "vcs") {
				t.Errorf("%s: carries the VCS field %s=%s", binary.name, setting.Key, setting.Value)
			}
		}
		for key, want := range map[string]string{"CGO_ENABLED": "0", "GOOS": binary.goos, "GOARCH": binary.goarch, "-trimpath": "true"} {
			if settings[key] != want {
				t.Errorf("%s: build setting %s is %q, want %q", binary.name, key, settings[key], want)
			}
		}
	}
}

func TestTheReleaseBinariesOfTheHostPlatformPrintTheVersionGivenToMakeDist(t *testing.T) {
	distDirectory := makeDist(t, "4.5.6-rc.2")

	for _, command := range []string{"customcode", "outpost"} {
		name := command + "-" + runtime.GOOS + "-" + runtime.GOARCH
		result := invoke(t, filepath.Join(distDirectory, name), "version")
		if result.exitCode != 0 || result.stdout != "4.5.6-rc.2\n" {
			t.Errorf("%s version: exit code %d, stdout %q, want 0 and %q", name, result.exitCode, result.stdout, "4.5.6-rc.2\n")
		}
	}
}

func TestMakeVerifyReproducibleBuildsTwiceFromDifferentDirectoriesAndFindsThemIdentical(t *testing.T) {
	if testing.Short() {
		t.Skip("builds every release binary twice from empty build caches")
	}
	command := exec.Command("make", "-s", "-C", repositoryRoot(t), "verify-reproducible", "VERSION=4.5.6-rc.2")
	command.Env = environmentWithoutMakeVariables()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("make verify-reproducible: %v\n%s", err, output)
	}

	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != 9 {
		t.Fatalf("output has %d lines, want eight checksums and a verdict:\n%s", len(lines), output)
	}
	for index, binary := range releaseBinaries {
		if !strings.HasSuffix(lines[index], "  "+binary.name) {
			t.Errorf("line %d is %q, want the checksum of %s", index+1, lines[index], binary.name)
		}
	}
	wantVerdict := "reproducible: two builds of version 4.5.6-rc.2 from different directories are identical"
	if lines[8] != wantVerdict {
		t.Errorf("verdict %q, want %q", lines[8], wantVerdict)
	}
}

func TestEveryServerReleaseBinaryEmbedsTheSPAAndNoOutpostDoes(t *testing.T) {
	distDirectory := makeDist(t, "4.5.6-rc.2")
	webManifest, err := os.ReadFile(filepath.Join(repositoryRoot(t), "web", "public", "manifest.webmanifest"))
	if err != nil {
		t.Fatal(err)
	}

	for _, binary := range releaseBinaries {
		content, err := os.ReadFile(filepath.Join(distDirectory, binary.name))
		if err != nil {
			t.Fatal(err)
		}
		isServer := strings.HasPrefix(binary.name, "customcode-")
		if embeds := bytes.Contains(content, webManifest); embeds != isServer {
			t.Errorf("%s: embeds the web manifest of the SPA: %t, want %t", binary.name, embeds, isServer)
		}
	}
}

func TestEveryReleaseServerCarriesTheFourOutpostBuildsOfTheSameDist(t *testing.T) {
	assertEveryServerCarriesTheOutpostBuildsBesideIt(t, makeDist(t, "4.5.6-rc.2"))
}

func TestTwoDistsOfOneCheckoutBuiltAtTheSameTimeEachCarryTheirOwnOutpostBuilds(t *testing.T) {
	root := repositoryRoot(t)
	type built struct {
		distDirectory string
		output        []byte
		err           error
	}
	dists := []built{{distDirectory: t.TempDir()}, {distDirectory: t.TempDir()}}
	var building sync.WaitGroup
	for index, version := range []string{"4.5.6-rc.2", "4.5.7"} {
		building.Go(func() {
			dists[index].output, dists[index].err = makeDistInto(root, dists[index].distDirectory, version)
		})
	}
	building.Wait()

	for _, dist := range dists {
		if dist.err != nil {
			t.Fatalf("make dist: %v\n%s", dist.err, dist.output)
		}
		assertEveryServerCarriesTheOutpostBuildsBesideIt(t, dist.distDirectory)
	}
}

func assertEveryServerCarriesTheOutpostBuildsBesideIt(t *testing.T, distDirectory string) {
	t.Helper()
	contents := map[string][]byte{}
	for _, binary := range releaseBinaries {
		content, err := os.ReadFile(filepath.Join(distDirectory, binary.name))
		if err != nil {
			t.Fatal(err)
		}
		contents[binary.name] = content
	}
	for _, server := range releaseBinaries {
		if !strings.HasPrefix(server.name, "customcode-") {
			continue
		}
		for _, outpost := range releaseBinaries {
			if !strings.HasPrefix(outpost.name, "outpost-") {
				continue
			}
			if !bytes.Contains(contents[server.name], contents[outpost.name]) {
				t.Errorf("%s does not carry the bytes of %s", server.name, outpost.name)
			}
		}
	}
}

func TestMakeDistLeavesNoOutpostBuildGitSees(t *testing.T) {
	makeDist(t, "4.5.6-rc.2")

	command := exec.Command("git", "status", "--porcelain", "--", "internal/outpostdist/builds")
	command.Dir = repositoryRoot(t)
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(output) != 0 {
		t.Errorf("make dist left files git sees:\n%s", output)
	}
}
