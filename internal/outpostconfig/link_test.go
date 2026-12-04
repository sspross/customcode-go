package outpostconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	linkInHome      = ".gemini/config"
	asideInHome     = ".gemini/config.pre-customcode"
	appliedInHome   = ".customcode/antigravity"
	appliedHashFile = appliedInHome + "/hash"
)

func (m *machine) assertLinkedToTheConfigDir() {
	m.t.Helper()
	info, err := os.Lstat(m.path(linkInHome))
	if err != nil {
		m.t.Fatalf("%s: %v", linkInHome, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		m.t.Fatalf("%s is not a link: %v", linkInHome, info.Mode())
	}
	resolved, err := filepath.EvalSymlinks(m.path(linkInHome))
	if err != nil {
		m.t.Fatal(err)
	}
	wanted, err := filepath.EvalSymlinks(m.path(appliedInHome))
	if err != nil {
		m.t.Fatal(err)
	}
	if resolved != wanted {
		m.t.Errorf("%s resolves to %s; want %s", linkInHome, resolved, wanted)
	}
}

func (m *machine) entriesBeside(inHome string) []string {
	m.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(m.path(inHome)))
	if err != nil {
		m.t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestAnApplyLinksTheFixedPathOfAHarnessToItsConfigDir(t *testing.T) {
	m := newMachine(t)

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertLinkedToTheConfigDir()
	m.assertFile(linkInHome+"/AGENTS.md", "mine\n")
	m.assertFile(appliedHashFile, firstHash+"\n")
	if names := m.entriesBeside(linkInHome); len(names) != 1 {
		t.Errorf("beside the link: %q; want the link alone", names)
	}
}

func TestAHarnessWithoutALinkPathGetsNoLink(t *testing.T) {
	m := newMachine(t)

	m.mustApply("claude", payloadTar(t, firstHash, file("CLAUDE.md", "hi\n")))

	m.assertAbsent(".gemini")
}

func TestALinkThatAlreadyResolvesToTheConfigDirIsLeftAsItIs(t *testing.T) {
	m := newMachine(t)
	if err := os.MkdirAll(m.path(".gemini"), 0o755); err != nil {
		t.Fatal(err)
	}
	relativeDestination := "../.customcode/antigravity"
	if err := os.Symlink(relativeDestination, m.path(linkInHome)); err != nil {
		t.Fatal(err)
	}

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	destination, err := os.Readlink(m.path(linkInHome))
	if err != nil {
		t.Fatal(err)
	}
	if destination != relativeDestination {
		t.Errorf("the link now points at %q; want it left at %q", destination, relativeDestination)
	}
	m.assertLinkedToTheConfigDir()
}

func TestALinkToSomewhereElseIsRepointedAndItsOldTargetStays(t *testing.T) {
	m := newMachine(t)
	m.write("elsewhere/AGENTS.md", "older\n")
	if err := os.MkdirAll(m.path(".gemini"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(m.path("elsewhere"), m.path(linkInHome)); err != nil {
		t.Fatal(err)
	}

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertLinkedToTheConfigDir()
	m.assertFile("elsewhere/AGENTS.md", "older\n")
	m.assertAbsent(asideInHome)
	if names := m.entriesBeside(linkInHome); len(names) != 1 {
		t.Errorf("beside the link: %q; want the link alone", names)
	}
}

func TestARealDirectoryAtTheLinkPathIsRenamedAsideAfterItsMachineLocalStateIsAdopted(t *testing.T) {
	m := newMachine(t)
	m.write(linkInHome+"/AGENTS.md", "from before customcode\n")
	m.write(linkInHome+"/config.json", "agy state\n")
	m.write(linkInHome+"/projects/app/notes", "agy project state\n")
	m.write(linkInHome+"/projects/app/kept", "older project state\n")
	m.write(linkInHome+"/rules/own.md", "my rule\n")
	m.write(appliedInHome+"/projects/app/kept", "state the Config Dir already holds\n")
	if err := os.Symlink("notes", m.path(linkInHome+"/projects/app/latest")); err != nil {
		t.Fatal(err)
	}

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertLinkedToTheConfigDir()
	m.assertFile(appliedInHome+"/AGENTS.md", "mine\n")
	m.assertFile(appliedInHome+"/config.json", "agy state\n")
	m.assertFile(appliedInHome+"/projects/app/notes", "agy project state\n")
	m.assertFile(appliedInHome+"/projects/app/kept", "state the Config Dir already holds\n")
	m.assertAbsent(appliedInHome + "/rules")
	if destination, err := os.Readlink(m.path(appliedInHome + "/projects/app/latest")); err != nil || destination != "notes" {
		t.Errorf("the adopted link points at %q (%v); want it copied as the link to notes", destination, err)
	}
	if info, err := os.Stat(m.path(appliedInHome + "/config.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the adopted config.json: %v, %v; want mode 0600 kept", info, err)
	}
	m.assertFile(asideInHome+"/AGENTS.md", "from before customcode\n")
	m.assertFile(asideInHome+"/config.json", "agy state\n")
	m.assertFile(asideInHome+"/projects/app/notes", "agy project state\n")
	m.assertFile(asideInHome+"/projects/app/kept", "older project state\n")
	m.assertFile(asideInHome+"/rules/own.md", "my rule\n")
	m.assertFile(appliedInHome+"/.customcode-manifest.json", `{"paths":["AGENTS.md"]}`+"\n")
}

func TestARealFileAtTheLinkPathIsRenamedAside(t *testing.T) {
	m := newMachine(t)
	m.write(linkInHome, "not a directory\n")

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertLinkedToTheConfigDir()
	m.assertFile(asideInHome, "not a directory\n")
}

func TestALaterRenameAsideTakesTheNextFreeNumberAndDeletesNothing(t *testing.T) {
	m := newMachine(t)
	m.write(asideInHome+"/AGENTS.md", "first\n")
	m.write(asideInHome+".2/AGENTS.md", "second\n")
	m.write(linkInHome+"/AGENTS.md", "third\n")

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertLinkedToTheConfigDir()
	m.assertFile(asideInHome+"/AGENTS.md", "first\n")
	m.assertFile(asideInHome+".2/AGENTS.md", "second\n")
	m.assertFile(asideInHome+".3/AGENTS.md", "third\n")
}

func TestALinkThatCannotBeMadeIsTheApplyErrorOfThatHarnessAndNoHashIsWritten(t *testing.T) {
	m := newMachine(t)
	m.write(".gemini", "a file where the directory of the link belongs\n")
	m.mustApply("claude", payloadTar(t, secondHash, file("CLAUDE.md", "hi\n")))

	result := m.apply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	if result.OK || !strings.Contains(result.Error, "~/.gemini/config") {
		t.Fatalf("result = %+v; want an error naming ~/.gemini/config", result)
	}
	m.assertAbsent(appliedHashFile)
	m.assertFile(".gemini", "a file where the directory of the link belongs\n")
	states := m.applier.States()
	assertState(t, states, "antigravity", nil, text(result.Error))
	assertState(t, states, "claude", text(secondHash), nil)
}
