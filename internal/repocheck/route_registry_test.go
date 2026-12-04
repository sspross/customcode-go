package repocheck_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const routeRegistryPackage = modulePath + "/internal/httpserver"

func packagesImporting(t *testing.T, imported string) []string {
	t.Helper()
	command := exec.Command("go", "list", "-f", `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}`, "./...")
	command.Dir = repositoryRoot(t)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var importers []string
	for line := range strings.Lines(string(output)) {
		fields := strings.Fields(line)
		if len(fields) > 1 && slices.Contains(fields[1:], imported) {
			importers = append(importers, fields[0])
		}
	}
	return importers
}

func TestEveryPackageThatRegistersRoutesIsLinkedIntoTheServer(t *testing.T) {
	importers := packagesImporting(t, routeRegistryPackage)
	if !slices.Contains(importers, modulePath+"/internal/servercli") {
		t.Fatalf("internal/servercli no longer imports %s; importers found: %v", routeRegistryPackage, importers)
	}
	linked := dependenciesOf(t, "./cmd/customcode")
	for _, importer := range importers {
		if !slices.Contains(linked, importer) {
			t.Errorf("%s imports the route registry but is not linked into cmd/customcode: "+
				"add internal/servercli/routes_<feature>.go with a blank import of it", importer)
		}
	}
}
