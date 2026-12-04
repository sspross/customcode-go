package npmlicense_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/npmlicense"
)

var allowed = []string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "ISC", "MPL-2.0"}

func file(content string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(content)}
}

func findings(t *testing.T, tree fstest.MapFS) []string {
	t.Helper()
	found, err := npmlicense.Findings(tree, allowed)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func assertFindings(t *testing.T, tree fstest.MapFS, want []string) {
	t.Helper()
	got := findings(t, tree)
	if !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestAnAllowedLicencePasses(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"": {"name": "frontend"},
			"node_modules/react": {"version": "19.2.8"},
			"node_modules/@scope/clone": {"version": "1.3.0"}
		}}`),
		"node_modules/react/package.json":        file(`{"license": "MIT"}`),
		"node_modules/@scope/clone/package.json": file(`{"license": "ISC"}`),
	}, nil)
}

func TestALicenceOutsideTheListIsNamedWithItsPackage(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/react": {"version": "19.2.8"},
			"node_modules/copyleft": {"version": "2.0.1"}
		}}`),
		"node_modules/react/package.json":    file(`{"license": "MIT"}`),
		"node_modules/copyleft/package.json": file(`{"license": "GPL-3.0-only"}`),
	}, []string{`copyleft 2.0.1: licence "GPL-3.0-only" is not allowed`})
}

func TestAPackageWithoutALicenceIsRefused(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/silent": {"version": "0.1.0"},
			"node_modules/legacy": {"version": "0.2.0"}
		}}`),
		"node_modules/silent/package.json": file(`{"name": "silent"}`),
		"node_modules/legacy/package.json": file(`{"license": {"type": "MIT"}}`),
	}, []string{
		"legacy 0.2.0: no identifiable licence",
		"silent 0.1.0: no identifiable licence",
	})
}

func TestADevelopmentPackageIsNotChecked(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/bundler": {"version": "8.2.2", "dev": true}
		}}`),
		"node_modules/bundler/package.json": file(`{"license": "GPL-3.0-only"}`),
	}, nil)
}

func TestANestedPackageIsNamedByItsOwnName(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/outer/node_modules/@scope/inner": {"version": "3.0.0"}
		}}`),
		"node_modules/outer/node_modules/@scope/inner/package.json": file(`{"license": "AGPL-3.0"}`),
	}, []string{`@scope/inner 3.0.0: licence "AGPL-3.0" is not allowed`})
}

func TestAShippedPackageThatIsNotInstalledIsRefused(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/absent": {"version": "1.0.0"}
		}}`),
	}, []string{"absent 1.0.0: not installed, run npm ci"})
}

func TestAnExpressionPassesWhenEveryChoiceLeadsToAnAllowedLicence(t *testing.T) {
	assertFindings(t, fstest.MapFS{
		"package-lock.json": file(`{"packages": {
			"node_modules/either": {"version": "1.0.0"},
			"node_modules/both": {"version": "1.0.0"},
			"node_modules/escape": {"version": "1.0.0"},
			"node_modules/tainted": {"version": "1.0.0"}
		}}`),
		"node_modules/either/package.json":  file(`{"license": "(MIT OR GPL-3.0-only)"}`),
		"node_modules/both/package.json":    file(`{"license": "MIT AND ISC"}`),
		"node_modules/escape/package.json":  file(`{"license": "(GPL-2.0-only OR LGPL-3.0-only)"}`),
		"node_modules/tainted/package.json": file(`{"license": "MIT AND GPL-3.0-only"}`),
	}, []string{
		`escape 1.0.0: licence "(GPL-2.0-only OR LGPL-3.0-only)" is not allowed`,
		`tainted 1.0.0: licence "MIT AND GPL-3.0-only" is not allowed`,
	})
}

func TestALockFileWithoutPackagesIsAnError(t *testing.T) {
	_, err := npmlicense.Findings(fstest.MapFS{"package-lock.json": file(`{}`)}, allowed)
	if err == nil {
		t.Fatal("a lock file without packages passed")
	}
}
