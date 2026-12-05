package repocheck_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/sspross/customcode-go"

var outpostPackages = []string{
	modulePath + "/cmd/outpost",
	modulePath + "/internal/agentstate",
	modulePath + "/internal/cli",
	modulePath + "/internal/configpath",
	modulePath + "/internal/harness",
	modulePath + "/internal/harnessprobe",
	modulePath + "/internal/osc7501",
	modulePath + "/internal/osupdates",
	modulePath + "/internal/outbound",
	modulePath + "/internal/outpost",
	modulePath + "/internal/outpostcli",
	modulePath + "/internal/outpostconfig",
	modulePath + "/internal/outpostdrop",
	modulePath + "/internal/outpostpath",
	modulePath + "/internal/outpostpty",
	modulePath + "/internal/outpostservice",
	modulePath + "/internal/outposttunnel",
	modulePath + "/internal/outpostuninstall",
	modulePath + "/internal/outpostupgrade",
	modulePath + "/internal/repostatus",
	modulePath + "/internal/setting",
	modulePath + "/internal/statusline",
	modulePath + "/internal/version",
	modulePath + "/internal/wire",
}

var packagesOfBothBinaries = []string{
	modulePath + "/internal/agentstate",
	modulePath + "/internal/cli",
	modulePath + "/internal/configpath",
	modulePath + "/internal/harness",
	modulePath + "/internal/osc7501",
	modulePath + "/internal/outbound",
	modulePath + "/internal/outpostpath",
	modulePath + "/internal/setting",
	modulePath + "/internal/version",
	modulePath + "/internal/wire",
}

func dependenciesOf(t *testing.T, packagePattern string) []string {
	t.Helper()
	command := exec.Command("go", "list", "-deps", packagePattern)
	command.Dir = repositoryRoot(t)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", packagePattern, err)
	}
	return strings.Fields(string(output))
}

func ownPackagesAmong(dependencies []string) []string {
	var own []string
	for _, dependency := range dependencies {
		if strings.HasPrefix(dependency, modulePath+"/") {
			own = append(own, dependency)
		}
	}
	slices.Sort(own)
	return own
}

func assertSamePackages(t *testing.T, listName string, linked, listed []string) {
	t.Helper()
	for _, dependency := range linked {
		if !slices.Contains(listed, dependency) {
			t.Errorf("%s is linked but not in %s", dependency, listName)
		}
	}
	for _, expected := range listed {
		if !slices.Contains(linked, expected) {
			t.Errorf("%s is in %s but no longer linked; the list has gone stale", expected, listName)
		}
	}
}

func TestOutpostBinaryLinksOnlyThePackagesListedForIt(t *testing.T) {
	assertSamePackages(t, "outpostPackages", ownPackagesAmong(dependenciesOf(t, "./cmd/outpost")), outpostPackages)
}

func TestThePackagesBothBinariesLinkAreTheListedOnesAndStayOnTheStandardLibrary(t *testing.T) {
	server := dependenciesOf(t, "./cmd/customcode")
	var linkedByBoth []string
	for _, dependency := range ownPackagesAmong(dependenciesOf(t, "./cmd/outpost")) {
		if slices.Contains(server, dependency) {
			linkedByBoth = append(linkedByBoth, dependency)
		}
	}
	assertSamePackages(t, "packagesOfBothBinaries", linkedByBoth, packagesOfBothBinaries)
	for _, shared := range packagesOfBothBinaries {
		for _, dependency := range dependenciesOf(t, "./"+strings.TrimPrefix(shared, modulePath+"/")) {
			firstElement, _, _ := strings.Cut(dependency, "/")
			isOfTheStandardLibrary := !strings.Contains(firstElement, ".")
			if !isOfTheStandardLibrary && !slices.Contains(packagesOfBothBinaries, dependency) {
				t.Errorf("%s, which both binaries link, depends on %s; it stays on the standard library", shared, dependency)
			}
		}
	}
}

func TestServerBinaryDependsOnItsOwnCommandTable(t *testing.T) {
	if !slices.Contains(dependenciesOf(t, "./cmd/customcode"), modulePath+"/internal/servercli") {
		t.Fatal("cmd/customcode no longer depends on internal/servercli; the server no longer links its commands")
	}
}

func TestTheConfigDirStateRulesDependOnTheHarnessFactsAndTheWireShapesOnly(t *testing.T) {
	allowed := []string{modulePath + "/internal/machinestate", modulePath + "/internal/harness", modulePath + "/internal/wire"}
	for _, dependency := range dependenciesOf(t, "./internal/machinestate") {
		if strings.HasPrefix(dependency, modulePath) && !slices.Contains(allowed, dependency) {
			t.Errorf("internal/machinestate depends on %s; its rules take no hub, store or socket", dependency)
		}
	}
}
