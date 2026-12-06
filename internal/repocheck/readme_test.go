package repocheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	readmePage                = "README.md"
	readmeInstallCommand      = "curl -fsSL " + installRepository + "/releases/latest/download/install.sh | sh"
	readmePinnedCommand       = "curl -fsSL " + installRepository + "/releases/download/v<version>/install.sh | sh -s -- --version <version>"
	readmeUninstallCommand    = readmeInstallCommand + " -s -- --uninstall"
	readmePinnedVersion       = "1.2.3-rc.1"
	lineEnd                   = "\n"
	readmeServerCLIPrefix     = "sudo -u customcode " + installedBinary + " "
	readmeDataDirectory       = "/var/lib/customcode"
	readmeEnrollCommandPrefix = readmeServerCLIPrefix + "enroll-command "
	readmeSetupLinkPrefix     = readmeServerCLIPrefix + "setup-link "
)

var (
	readmeOutline = []string{
		"## Quick start",
		"## Features",
		"## How it works",
		"## Not for you if",
		"## Trust",
		"## Docs",
		"## Status and licence",
	}
	readmeTargetsLaterTicketsAdd = []string{
		"docs/assets/rucksack.gif",
	}
	readmeTrustTargets = []string{
		"docs/what-leaves-your-machines.md",
		"SECURITY.md",
		"SECURITY.md#verifying-a-release",
	}
	markdownLinkTarget     = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	markdownHeading        = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)
	droppedFromAnAnchor    = regexp.MustCompile("[^a-z0-9 _-]")
	printedSetupLink       = regexp.MustCompile(`^http://localhost:8000/accounts/setup/[A-Za-z0-9_-]{43}\n$`)
	printedEnrollCommand   = regexp.MustCompile(`^sh -c 'script=\$\(curl -fsS "\$1/outpost/install\.sh"\) && sh -c "\$script" install\.sh --token "\$2" --url "\$1"' enroll http://localhost:8000 [A-Za-z0-9_-]{43}\n$`)
	linkWithANetworkScheme = regexp.MustCompile(`^[a-z]+://`)
)

func readFromTheRepository(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func onlyLineStartingWith(t *testing.T, path, prefix string) string {
	t.Helper()
	var found []string
	for line := range strings.SplitSeq(readFromTheRepository(t, path), "\n") {
		if strings.HasPrefix(line+lineEnd, prefix) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s holds %d lines starting with %q, want one: %q", path, len(found), prefix, found)
	}
	return found[0]
}

func anchorsOf(page string) []string {
	var anchors []string
	for _, match := range markdownHeading.FindAllStringSubmatch(page, -1) {
		lowered := strings.ToLower(strings.TrimSpace(match[1]))
		anchors = append(anchors, strings.ReplaceAll(droppedFromAnAnchor.ReplaceAllString(lowered, ""), " ", "-"))
	}
	return anchors
}

func TestTheReadmeKeepsItsOutlineAndHasNoOtherSection(t *testing.T) {
	var sections []string
	for line := range strings.SplitSeq(readFromTheRepository(t, readmePage), "\n") {
		if strings.HasPrefix(line, "## ") {
			sections = append(sections, line)
		}
	}
	if !slices.Equal(sections, readmeOutline) {
		t.Fatalf("sections of %s: %q, want %q", readmePage, sections, readmeOutline)
	}
}

func TestTheReadmeUninstallCommandIsTheOneTheInstallPageDocuments(t *testing.T) {
	for _, page := range []string{readmePage, installPage} {
		if documented := onlyLineStartingWith(t, page, readmeInstallCommand+" -s"); documented != readmeUninstallCommand {
			t.Errorf("%s: %q, want %q", page, documented, readmeUninstallCommand)
		}
	}
}

func TestTheReadmeInstallCommandsAreTheOnesTheInstallScriptAccepts(t *testing.T) {
	commands := []string{
		onlyLineStartingWith(t, readmePage, readmeInstallCommand+lineEnd),
		onlyLineStartingWith(t, readmePage, "curl -fsSL "+installRepository+"/releases/download/"),
	}
	if want := []string{readmeInstallCommand, readmePinnedCommand}; !slices.Equal(commands, want) {
		t.Fatalf("install commands of %s: %q, want %q", readmePage, commands, want)
	}
	for _, command := range commands {
		_, afterThePipe, _ := strings.Cut(command, " | ")
		arguments := strings.Fields(strings.ReplaceAll(strings.TrimPrefix(strings.TrimPrefix(afterThePipe, "sh"), " -s --"), "<version>", readmePinnedVersion))
		host := newInstallHost(t)
		host.publish(t, readmePinnedVersion, installServerBuild)

		run := host.runWithoutTerminal(t, arguments...)

		requireInstallSucceeded(t, run)
	}
}

func TestTheBuiltServerAcceptsTheReadmeServerCommandsAsWritten(t *testing.T) {
	binary := filepath.Join(makeBuild(t), "customcode")
	dataDirectory := filepath.Join(t.TempDir(), "data")
	for prefix, printed := range map[string]*regexp.Regexp{
		readmeEnrollCommandPrefix: printedEnrollCommand,
		readmeSetupLinkPrefix:     printedSetupLink,
	} {
		documented := onlyLineStartingWith(t, readmePage, prefix)
		arguments := strings.Fields(replacedOnce(t, strings.TrimPrefix(documented, readmeServerCLIPrefix), readmeDataDirectory, dataDirectory))

		command := exec.Command(binary, arguments...)
		command.Env = environmentWithoutServerSettings()

		stdout, err := command.Output()

		if err != nil || !printed.Match(stdout) {
			t.Errorf("%q: %v, stdout %q; want output matching %s", documented, err, stdout, printed)
		}
	}
}

func TestEveryRelativeLinkOfTheReadmeResolves(t *testing.T) {
	root := repositoryRoot(t)
	readme := readFromTheRepository(t, readmePage)
	var targets []string
	for _, match := range markdownLinkTarget.FindAllStringSubmatch(readme, -1) {
		targets = append(targets, match[1])
	}
	for _, target := range readmeTrustTargets {
		if !slices.Contains(targets, target) {
			t.Errorf("%s does not link %s", readmePage, target)
		}
	}
	for _, target := range targets {
		if linkWithANetworkScheme.MatchString(target) {
			continue
		}
		path, anchor, _ := strings.Cut(target, "#")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err != nil {
			if !slices.Contains(readmeTargetsLaterTicketsAdd, path) {
				t.Errorf("%s links %s, which does not exist", readmePage, target)
			}
			continue
		}
		if anchor != "" && !slices.Contains(anchorsOf(readFromTheRepository(t, path)), anchor) {
			t.Errorf("%s links %s, and %s has no heading for that anchor", readmePage, target, path)
		}
	}
}
