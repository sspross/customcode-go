package repocheck_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const outpostFeatureRegistration = "outpost.RegisterFeature("

func packagesRegisteringAnOutpostFeature(t *testing.T) []string {
	t.Helper()
	root := repositoryRoot(t)
	var registering []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(content, []byte(outpostFeatureRegistration)) {
			relative, _ := filepath.Rel(root, filepath.Dir(path))
			registering = append(registering, modulePath+"/"+filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(registering)
	return slices.Compact(registering)
}

func TestEveryPackageThatRegistersAnOutpostFeatureIsLinkedIntoTheOutpost(t *testing.T) {
	registering := packagesRegisteringAnOutpostFeature(t)
	want := []string{
		modulePath + "/internal/osupdates",
		modulePath + "/internal/outpostcli",
		modulePath + "/internal/outpostdrop",
		modulePath + "/internal/outposttunnel",
		modulePath + "/internal/repostatus",
	}
	if !slices.Equal(registering, want) {
		t.Errorf("packages registering an Outpost feature = %q; want %q", registering, want)
	}
	linked := dependenciesOf(t, "./cmd/outpost")
	for _, feature := range registering {
		if !slices.Contains(linked, feature) {
			t.Errorf("%s registers an Outpost feature but is not linked into cmd/outpost: "+
				"add internal/outpostcli/feature_<name>.go with a blank import of it", feature)
		}
	}
}

func TestTheOutpostsRunCommandNamesNoSelfRegisteringFeature(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "internal", "outpostcli", "run.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, feature := range packagesRegisteringAnOutpostFeature(t) {
		if feature != modulePath+"/internal/outpostcli" && bytes.Contains(content, []byte(`"`+feature+`"`)) {
			t.Errorf("internal/outpostcli/run.go imports %s, which registers itself", feature)
		}
	}
}
