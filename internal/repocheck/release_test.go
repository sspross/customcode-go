package repocheck_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const releaseChangelog = `# Changelog

## [Unreleased]

## [1.2.3] - 2027-03-01

### Upgrade notes

- Nothing to do.

### Added

- The stable release.

## [1.2.3-rc.1] - 2027-02-20

### Added

- The release candidate.
`

var releaseAssets = []string{
	"outpost-linux-amd64",
	"outpost-linux-arm64",
	"outpost-darwin-amd64",
	"outpost-darwin-arm64",
	"customcode-linux-amd64",
	"customcode-linux-arm64",
	"customcode-darwin-amd64",
	"customcode-darwin-arm64",
	"SHA256SUMS",
	"install.sh",
	"sbom.cdx.json",
	"THIRD_PARTY_NOTICES",
}

func writeReleaseChangelog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(path, []byte(releaseChangelog), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReleaseNotesPrintsTheChangelogSectionOfTheVersion(t *testing.T) {
	output, err := makeTarget(t, repositoryRoot(t), "-s", "release-notes", "VERSION=1.2.3", "CHANGELOG="+writeReleaseChangelog(t))

	if err != nil {
		t.Fatalf("make release-notes failed\n%s", output)
	}
	want := "### Upgrade notes\n\n- Nothing to do.\n\n### Added\n\n- The stable release.\n"
	if output != want {
		t.Fatalf("release notes: %q, want %q", output, want)
	}
}

func TestReleaseNotesFailsForAVersionWithoutAChangelogSection(t *testing.T) {
	output, err := makeTarget(t, repositoryRoot(t), "-s", "release-notes", "VERSION=1.2.4", "CHANGELOG="+writeReleaseChangelog(t))

	if err == nil {
		t.Fatalf("make release-notes passed for a version without a section\n%s", output)
	}
	if !strings.Contains(output, `the changelog has no section for this version: "1.2.4"`) {
		t.Fatalf("output does not name the missing section\n%s", output)
	}
}

func TestTheChangelogOpensWithAnUnreleasedSectionThatHasText(t *testing.T) {
	root := repositoryRoot(t)
	content, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	firstSection := strings.Index(string(content), "\n## ")
	if firstSection < 0 || !strings.HasPrefix(string(content)[firstSection+1:], "## [Unreleased]\n") {
		t.Fatalf("the first section of CHANGELOG.md is not [Unreleased]")
	}

	output, err := makeTarget(t, root, "-s", "release-notes", "VERSION=Unreleased")

	if err != nil {
		t.Fatalf("the Unreleased section cannot be read\n%s", output)
	}
}

type publishedRelease struct {
	output    string
	err       error
	arguments []string
	notes     string
	ghWasRun  bool
}

func publishRelease(t *testing.T, tag string, missingAsset string) publishedRelease {
	t.Helper()
	root := repositoryRoot(t)
	distDirectory := t.TempDir()
	for _, asset := range releaseAssets {
		if asset == missingAsset {
			continue
		}
		if err := os.WriteFile(filepath.Join(distDirectory, asset), []byte(asset+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recordDirectory := t.TempDir()
	argumentsFile := filepath.Join(recordDirectory, "arguments")
	notesFile := filepath.Join(recordDirectory, "notes")
	fakeGH := filepath.Join(recordDirectory, "gh")
	fakeGHScript := `#!/bin/sh
for argument in "$@"; do
	printf '%s\n' "$argument" >>"$RECORDED_ARGUMENTS"
done
previous=""
for argument in "$@"; do
	if [ "$previous" = "--notes-file" ]; then
		cp "$argument" "$RECORDED_NOTES"
	fi
	previous="$argument"
done
`
	if err := os.WriteFile(fakeGH, []byte(fakeGHScript), 0o755); err != nil {
		t.Fatal(err)
	}

	command := exec.Command("sh", filepath.Join(root, "scripts", "publish-release.sh"), tag)
	command.Dir = root
	command.Env = append(environmentWithoutMakeVariables(),
		"GH="+fakeGH,
		"DIST_DIR="+distDirectory,
		"CHANGELOG="+writeReleaseChangelog(t),
		"RECORDED_ARGUMENTS="+argumentsFile,
		"RECORDED_NOTES="+notesFile,
	)
	output, err := command.CombinedOutput()
	result := publishedRelease{output: string(output), err: err}

	recorded, readErr := os.ReadFile(argumentsFile)
	if readErr != nil {
		return result
	}
	result.ghWasRun = true
	result.arguments = strings.Split(strings.TrimSuffix(string(recorded), "\n"), "\n")
	for index, argument := range result.arguments {
		if strings.HasPrefix(argument, distDirectory+"/") {
			result.arguments[index] = "<dist>/" + strings.TrimPrefix(argument, distDirectory+"/")
		}
		if index > 0 && result.arguments[index-1] == "--notes-file" {
			result.arguments[index] = "<notes>"
		}
	}
	notes, readErr := os.ReadFile(notesFile)
	if readErr != nil {
		t.Fatal(readErr)
	}
	result.notes = string(notes)
	return result
}

var publishedAssetArguments = []string{
	"<dist>/outpost-linux-amd64",
	"<dist>/outpost-linux-arm64",
	"<dist>/outpost-darwin-amd64",
	"<dist>/outpost-darwin-arm64",
	"<dist>/customcode-linux-amd64",
	"<dist>/customcode-linux-arm64",
	"<dist>/customcode-darwin-amd64",
	"<dist>/customcode-darwin-arm64",
	"<dist>/SHA256SUMS",
	"<dist>/install.sh",
	"<dist>/sbom.cdx.json",
	"<dist>/THIRD_PARTY_NOTICES",
}

func TestPublishReleaseCreatesAStableReleaseWithTheAssetsAndTheChangelogSection(t *testing.T) {
	release := publishRelease(t, "v1.2.3", "")

	if release.err != nil {
		t.Fatalf("publish-release.sh failed\n%s", release.output)
	}
	want := append([]string{"release", "create", "v1.2.3", "--verify-tag", "--title", "v1.2.3", "--notes-file", "<notes>"}, publishedAssetArguments...)
	if !slices.Equal(release.arguments, want) {
		t.Fatalf("gh arguments: %q, want %q", release.arguments, want)
	}
	wantNotes := "### Upgrade notes\n\n- Nothing to do.\n\n### Added\n\n- The stable release.\n"
	if release.notes != wantNotes {
		t.Fatalf("release text: %q, want %q", release.notes, wantNotes)
	}
}

func TestPublishReleaseMarksAHyphenatedTagAsPreRelease(t *testing.T) {
	release := publishRelease(t, "v1.2.3-rc.1", "")

	if release.err != nil {
		t.Fatalf("publish-release.sh failed\n%s", release.output)
	}
	want := append([]string{"release", "create", "v1.2.3-rc.1", "--verify-tag", "--title", "v1.2.3-rc.1", "--notes-file", "<notes>", "--prerelease"}, publishedAssetArguments...)
	if !slices.Equal(release.arguments, want) {
		t.Fatalf("gh arguments: %q, want %q", release.arguments, want)
	}
	if wantNotes := "### Added\n\n- The release candidate.\n"; release.notes != wantNotes {
		t.Fatalf("release text: %q, want %q", release.notes, wantNotes)
	}
}

func TestPublishReleasePublishesNothingForATagWithoutAChangelogSection(t *testing.T) {
	release := publishRelease(t, "v1.2.4", "")

	if release.err == nil {
		t.Fatalf("publish-release.sh passed for a tag without a changelog section\n%s", release.output)
	}
	if release.ghWasRun {
		t.Fatalf("gh was run with %q", release.arguments)
	}
	if !strings.Contains(release.output, `the changelog has no section for this version: "1.2.4"`) {
		t.Fatalf("output does not name the missing section\n%s", release.output)
	}
}

func TestPublishReleasePublishesNothingWhenAnAssetIsMissing(t *testing.T) {
	for _, missing := range []string{"outpost-darwin-arm64", "SHA256SUMS", "sbom.cdx.json", "THIRD_PARTY_NOTICES"} {
		release := publishRelease(t, "v1.2.3", missing)

		if release.err == nil {
			t.Fatalf("publish-release.sh passed without %s\n%s", missing, release.output)
		}
		if release.ghWasRun {
			t.Fatalf("gh was run without %s", missing)
		}
		if !strings.Contains(release.output, "missing release asset: ") || !strings.Contains(release.output, missing) {
			t.Fatalf("output does not name %s\n%s", missing, release.output)
		}
	}
}

func TestPublishReleaseRefusesATagThatIsNotAVersionTag(t *testing.T) {
	for _, tag := range []string{"1.2.3", "v", "release-1.2.3"} {
		release := publishRelease(t, tag, "")

		if release.err == nil {
			t.Fatalf("publish-release.sh passed for tag %q\n%s", tag, release.output)
		}
		if release.ghWasRun {
			t.Fatalf("gh was run for tag %q", tag)
		}
	}
}

func TestSBOMListsTheLinkedModulesAndIsDeterministic(t *testing.T) {
	skipLicenseRunWhenShort(t)
	root := repositoryRoot(t)
	first := filepath.Join(t.TempDir(), "sbom.cdx.json")
	second := filepath.Join(t.TempDir(), "sbom.cdx.json")

	for _, file := range []string{first, second} {
		if output, err := makeTarget(t, root, "sbom", "SBOM_FILE="+file); err != nil {
			t.Fatalf("make sbom failed\n%s", output)
		}
	}

	firstContent, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondContent, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstContent) != string(secondContent) {
		t.Errorf("two runs of make sbom differ")
	}
	var sbom struct {
		BOMFormat string `json:"bomFormat"`
		Metadata  struct {
			Component struct {
				Name string `json:"name"`
			} `json:"component"`
		} `json:"metadata"`
		Components []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if err := json.Unmarshal(firstContent, &sbom); err != nil {
		t.Fatal(err)
	}
	if sbom.BOMFormat != "CycloneDX" {
		t.Errorf("bomFormat: %q, want CycloneDX", sbom.BOMFormat)
	}
	if want := "github.com/sspross/customcode-go"; sbom.Metadata.Component.Name != want {
		t.Errorf("main component: %q, want %q", sbom.Metadata.Component.Name, want)
	}
	var components []string
	for _, component := range sbom.Components {
		components = append(components, component.Name+" "+component.Version)
	}
	for _, expected := range []string{"modernc.org/sqlite v1.64.0", "github.com/coder/websocket v1.8.15", "std go1.27.4"} {
		if !slices.Contains(components, expected) {
			t.Errorf("the SBOM lacks %q, it lists %q", expected, components)
		}
	}
}

func TestTheOneAttestationStepOfTheReleaseWorkflowRunsForAPublicRepositoryOnly(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	attestationSteps := 0
	for _, step := range strings.Split(string(content), "\n      - ")[1:] {
		if !strings.Contains(step, "uses: actions/attest@") {
			continue
		}
		attestationSteps++
		if !strings.Contains(step, "\n        if: ${{ !github.event.repository.private }}\n") {
			t.Errorf("an attestation step would run in a private repository, where GitHub refuses it:\n%s", step)
		}
	}
	if attestationSteps != 1 {
		t.Errorf("release.yml has %d attestation steps, want the one for the binaries", attestationSteps)
	}
}

func TestAReleaseHoldsNoContainerImageOfTheServer(t *testing.T) {
	root := repositoryRoot(t)
	if _, err := os.Stat(filepath.Join(root, "Dockerfile")); !os.IsNotExist(err) {
		t.Errorf("the repository root holds a Dockerfile; ADR 0010 dropped the image of the server: %v", err)
	}
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sign := range []string{"docker ", "packages: write"} {
		if strings.Contains(string(workflow), sign) {
			t.Errorf("release.yml holds %q; a release publishes binaries only", sign)
		}
	}
}
