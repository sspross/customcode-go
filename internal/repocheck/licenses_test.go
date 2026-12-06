package repocheck_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func licensesScript(t *testing.T, directory string, arguments ...string) (string, error) {
	t.Helper()
	script := filepath.Join(repositoryRoot(t), "scripts", "licenses.sh")
	command := exec.Command("sh", append([]string{script}, arguments...)...)
	command.Dir = directory
	command.Env = environmentWithoutMakeVariables()
	output, err := command.CombinedOutput()
	return string(output), err
}

func licenseFixture(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(repositoryRoot(t), "internal", "repocheck", "testdata", "licenses", name)
}

func skipLicenseRunWhenShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs the licence tool over the dependency graph")
	}
}

func TestLicensesPassOnTheRepository(t *testing.T) {
	skipLicenseRunWhenShort(t)

	output, err := makeTarget(t, repositoryRoot(t), "licenses")

	if err != nil {
		t.Fatalf("make licenses failed on the repository\n%s", output)
	}
}

func TestLicenseCheckRefusesAGPLDependency(t *testing.T) {
	skipLicenseRunWhenShort(t)

	output, err := licensesScript(t, licenseFixture(t, "gpl"), "check")

	if err == nil {
		t.Fatalf("the licence check passed over a GPL dependency\n%s", output)
	}
	if !strings.Contains(output, "Not allowed license 'GPL-3.0' found for library 'fixture.example/gpldep'") {
		t.Errorf("output does not name the GPL module\n%s", output)
	}
}

func TestLicenseCheckRefusesAnUnidentifiableLicence(t *testing.T) {
	skipLicenseRunWhenShort(t)

	output, err := licensesScript(t, licenseFixture(t, "unidentified"), "check")

	if err == nil {
		t.Fatalf("the licence check passed over an unidentifiable licence\n%s", output)
	}
	if !strings.Contains(output, "Did not find license for library 'fixture.example/unidentifieddep'") {
		t.Errorf("output does not name the module without an identifiable licence\n%s", output)
	}
}

func TestNoticesAreDeterministic(t *testing.T) {
	skipLicenseRunWhenShort(t)
	root := repositoryRoot(t)
	first := filepath.Join(t.TempDir(), "THIRD_PARTY_NOTICES")
	second := filepath.Join(t.TempDir(), "THIRD_PARTY_NOTICES")

	for _, file := range []string{first, second} {
		if output, err := makeTarget(t, root, "notices", "NOTICES_FILE="+file); err != nil {
			t.Fatalf("make notices failed\n%s", output)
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
	if !bytes.Equal(firstContent, secondContent) {
		t.Errorf("two runs of make notices differ")
	}
	for _, expected := range []string{
		"modernc.org/sqlite v1.64.0 (BSD-3-Clause)",
		"golang.org/x/sys v0.50.0 (BSD-3-Clause)",
		"Redistribution and use in source and binary forms",
	} {
		if !strings.Contains(string(firstContent), expected) {
			t.Errorf("the notices lack %q", expected)
		}
	}
	if strings.Contains(string(firstContent), "golang.org/x/sys/unix v0.49.0") {
		t.Errorf("the notices repeat the licence of one module for its packages")
	}
	if strings.Contains(string(firstContent), root) {
		t.Errorf("the notices hold the path of the checkout")
	}
}

func TestLicenseCheckRefusesAGPLPackageInTheSPABundle(t *testing.T) {
	skipLicenseRunWhenShort(t)
	directory := repositoryCopy(t)
	plant(t, directory, "web/package-lock.json", `{"packages": {"node_modules/copyleft": {"version": "2.0.1"}}}`)
	plant(t, directory, "web/node_modules/copyleft/package.json", `{"license": "GPL-3.0-only"}`)

	output, err := licensesScript(t, directory, "check")

	if err == nil {
		t.Fatalf("the licence check passed over a GPL package in the SPA bundle\n%s", output)
	}
	if !strings.Contains(output, `copyleft 2.0.1: licence "GPL-3.0-only" is not allowed`) {
		t.Errorf("output does not name the GPL package\n%s", output)
	}
}
