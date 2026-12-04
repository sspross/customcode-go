package repocheck_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/sspross/customcode-go"

var serverOnlyPackages = []string{
	modulePath + "/cmd/customcode",
	modulePath + "/internal/servercli",
	modulePath + "/internal/store",
	modulePath + "/internal/account",
	modulePath + "/internal/httpserver",
	modulePath + "/internal/api",
	modulePath + "/internal/web",
	modulePath + "/internal/webroutes",
	modulePath + "/internal/outpostdist",
	modulePath + "/internal/apitest",
	modulePath + "/internal/statuspoll",
	modulePath + "/internal/telemetry",
	modulePath + "/internal/workspace",
	modulePath + "/internal/layout",
	modulePath + "/internal/notebook",
	modulePath + "/internal/tlsfiles",
	modulePath + "/internal/tlsfiles/tlsfilestest",
	modulePath + "/internal/configstore",
	modulePath + "/internal/agentconfig",
	modulePath + "/internal/configpayload",
	modulePath + "/internal/outposthub",
	modulePath + "/internal/outpostsocket",
	modulePath + "/internal/fakeoutpost",
	modulePath + "/internal/settingsguard",
	modulePath + "/internal/terminal",
	modulePath + "/internal/terminalsocket",
	modulePath + "/internal/upgradepolicy",
	modulePath + "/internal/agentstatus",
	modulePath + "/internal/repowatch",
	modulePath + "/internal/osupdatewarning",
	modulePath + "/internal/editortunnel",
	modulePath + "/internal/filedrop",
	modulePath + "/internal/parcel",
	modulePath + "/internal/rucksack",
	modulePath + "/internal/configsync",
	modulePath + "/internal/skillimport",
	modulePath + "/internal/skillimport/skilltest",
	modulePath + "/internal/envvars",
	modulePath + "/internal/spawnenv",
	modulePath + "/internal/skillcommands",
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

func TestOutpostBinaryDependsOnNoServerOnlyPackage(t *testing.T) {
	for _, dependency := range dependenciesOf(t, "./cmd/outpost") {
		if slices.Contains(serverOnlyPackages, dependency) {
			t.Errorf("cmd/outpost depends on the server-only package %s", dependency)
		}
	}
}

func TestServerBinaryDependsOnItsOwnCommandTable(t *testing.T) {
	if !slices.Contains(dependenciesOf(t, "./cmd/customcode"), modulePath+"/internal/servercli") {
		t.Fatal("cmd/customcode no longer depends on internal/servercli; the server-only list has gone stale")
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
