package changelog_test

import (
	"errors"
	"testing"

	"github.com/sspross/customcode-go/internal/changelog"
)

const sample = `# Changelog

All notable changes are listed here.

## [Unreleased]

## [0.2.0] - 2027-02-01

### Upgrade notes

- Restart the server after the upgrade.

### Added

- The Notebook.

## [0.2.0-rc.1] - 2027-01-20

### Added

- A release candidate.

## [0.1.0] - 2027-01-05

### Added

- The first release.

[Unreleased]: https://github.com/sspross/customcode-go/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/sspross/customcode-go/compare/v0.1.0...v0.2.0
`

func TestSectionReturnsTheTextBetweenAVersionHeadingAndTheNextOne(t *testing.T) {
	section, err := changelog.Section(sample, "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	want := "### Upgrade notes\n\n- Restart the server after the upgrade.\n\n### Added\n\n- The Notebook.\n"
	if section != want {
		t.Fatalf("section: %q, want %q", section, want)
	}
}

func TestSectionMatchesAPreReleaseVersionExactly(t *testing.T) {
	section, err := changelog.Section(sample, "0.2.0-rc.1")
	if err != nil {
		t.Fatal(err)
	}
	want := "### Added\n\n- A release candidate.\n"
	if section != want {
		t.Fatalf("section: %q, want %q", section, want)
	}
}

func TestSectionOfTheLastVersionStopsBeforeTheLinkDefinitions(t *testing.T) {
	section, err := changelog.Section(sample, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	want := "### Added\n\n- The first release.\n"
	if section != want {
		t.Fatalf("section: %q, want %q", section, want)
	}
}

func TestSectionAcceptsAHeadingWithoutADate(t *testing.T) {
	section, err := changelog.Section("## [0.3.0]\n\n- One change.\n", "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if want := "- One change.\n"; section != want {
		t.Fatalf("section: %q, want %q", section, want)
	}
}

func TestSectionRefusesAVersionWithoutAHeading(t *testing.T) {
	for _, version := range []string{"0.3.0", "0.2", "0.2.0-rc", ""} {
		_, err := changelog.Section(sample, version)
		if !errors.Is(err, changelog.ErrNoSection) {
			t.Fatalf("version %q: error %v, want ErrNoSection", version, err)
		}
	}
}

func TestSectionRefusesASectionWithoutText(t *testing.T) {
	_, err := changelog.Section(sample, "Unreleased")
	if !errors.Is(err, changelog.ErrEmptySection) {
		t.Fatalf("error %v, want ErrEmptySection", err)
	}
}

func TestSectionKeepsAThirdLevelHeadingThatLooksLikeAVersion(t *testing.T) {
	section, err := changelog.Section("## [0.3.0]\n\n### [note]\n\ntext\n\n## [0.2.0]\n\nolder\n", "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if want := "### [note]\n\ntext\n"; section != want {
		t.Fatalf("section: %q, want %q", section, want)
	}
}
