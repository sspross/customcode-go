package outpostconfig_test

import (
	"os"
	"strings"
	"testing"
	"time"
)

const (
	realSettingsInHome  = ".gemini/antigravity-cli/settings.json"
	realSettingsAside   = realSettingsInHome + ".pre-customcode"
	reporterCommandLine = "~/.customcode/outpost/outpost statusline --harness antigravity"
	carriedSettingsFile = `{"statusLine": {"type": "command", "command": "` + reporterCommandLine + `"}, "theme": "dark"}`
)

func (m *machine) assertMode(relative string, want os.FileMode) {
	m.t.Helper()
	info, err := os.Stat(m.path(relative))
	if err != nil {
		m.t.Errorf("%s: %v", relative, err)
		return
	}
	if info.Mode().Perm() != want {
		m.t.Errorf("%s has mode %o; want %o", relative, info.Mode().Perm(), want)
	}
}

func TestCarriedSettingsAreWrittenToTheFileTheHarnessReadsWhenItIsMissing(t *testing.T) {
	m := newMachine(t)

	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", carriedSettingsFile)))

	m.assertFile(realSettingsInHome, strings.Join([]string{
		`{`,
		`  "statusLine": {`,
		`    "type": "command",`,
		`    "command": "` + reporterCommandLine + `"`,
		`  },`,
		`  "theme": "dark"`,
		`}`,
		``,
	}, "\n"))
	m.assertMode(realSettingsInHome, 0o600)
	m.assertFile(appliedHashFile, firstHash+"\n")
}

func TestCarriedTopLevelKeysWinAndEveryOtherKeyOfTheRealFileStays(t *testing.T) {
	m := newMachine(t)
	m.write(realSettingsInHome, `{"trustedWorkspaces": ["/srv/app", "/srv/site"], "statusLine": {"type": "command", "command": "mine", "padding": 2}, "telemetry": false}`)
	if err := os.Chmod(m.path(realSettingsInHome), 0o640); err != nil {
		t.Fatal(err)
	}

	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", carriedSettingsFile)))

	m.assertFile(realSettingsInHome, strings.Join([]string{
		`{`,
		`  "trustedWorkspaces": [`,
		`    "/srv/app",`,
		`    "/srv/site"`,
		`  ],`,
		`  "statusLine": {`,
		`    "type": "command",`,
		`    "command": "` + reporterCommandLine + `"`,
		`  },`,
		`  "telemetry": false,`,
		`  "theme": "dark"`,
		`}`,
		``,
	}, "\n"))
	m.assertMode(realSettingsInHome, 0o640)
	m.assertAbsent(realSettingsAside)
	if names := m.entriesBeside(realSettingsInHome); len(names) != 1 {
		t.Errorf("beside the settings file: %q; want the file alone", names)
	}
}

func TestAKeyThatIsNoLongerCarriedStaysInTheRealFile(t *testing.T) {
	m := newMachine(t)
	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", `{"theme": "dark", "vim": true}`)))

	m.mustApply("antigravity", payloadTar(t, secondHash, file("settings.json", `{"theme": "light"}`)))

	m.assertFile(realSettingsInHome, "{\n  \"theme\": \"light\",\n  \"vim\": true\n}\n")
}

func TestARealFileThatAlreadyHoldsTheCarriedKeysIsNotRewritten(t *testing.T) {
	m := newMachine(t)
	alreadyMerged := `{"theme":"dark","statusLine":{"command":"` + reporterCommandLine + `","type":"command"},"trustedWorkspaces":[]}`
	m.write(realSettingsInHome, alreadyMerged)
	longAgo := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(m.path(realSettingsInHome), longAgo, longAgo); err != nil {
		t.Fatal(err)
	}

	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", carriedSettingsFile)))

	m.assertFile(realSettingsInHome, alreadyMerged)
	if info, err := os.Stat(m.path(realSettingsInHome)); err != nil || !info.ModTime().Equal(longAgo) {
		t.Errorf("the settings file was rewritten: %v, %v", info, err)
	}
}

func TestARealFileThatDoesNotParseIsRenamedAsideAndNeverDeleted(t *testing.T) {
	for name, unparseable := range map[string]string{
		"broken JSON":   `{"trustedWorkspaces": [`,
		"not an object": `["/srv/app"]`,
		"empty":         ``,
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			m.write(realSettingsInHome, unparseable)
			m.write(realSettingsAside, "an earlier one\n")

			m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", `{"theme": "dark"}`)))

			m.assertFile(realSettingsInHome, "{\n  \"theme\": \"dark\"\n}\n")
			m.assertMode(realSettingsInHome, 0o600)
			m.assertFile(realSettingsAside, "an earlier one\n")
			m.assertFile(realSettingsAside+".2", unparseable)
		})
	}
}

func TestADirectoryWhereTheRealFileBelongsIsRenamedAside(t *testing.T) {
	m := newMachine(t)
	m.write(realSettingsInHome+"/inside", "kept\n")

	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", `{"theme": "dark"}`)))

	m.assertFile(realSettingsInHome, "{\n  \"theme\": \"dark\"\n}\n")
	m.assertFile(realSettingsAside+"/inside", "kept\n")
}

func TestWithoutCarriedSettingsTheRealFileIsNeitherMadeNorChanged(t *testing.T) {
	m := newMachine(t)

	m.mustApply("antigravity", payloadTar(t, firstHash, file("AGENTS.md", "mine\n")))

	m.assertAbsent(".gemini/antigravity-cli")

	m.write(realSettingsInHome, `{"trustedWorkspaces": ["/srv/app"]}`)
	m.mustApply("antigravity", payloadTar(t, secondHash, file("AGENTS.md", "mine\n")))

	m.assertFile(realSettingsInHome, `{"trustedWorkspaces": ["/srv/app"]}`)
}

func TestSettingsOfAHarnessWithoutAMergeTargetAreNotMergedAnywhere(t *testing.T) {
	m := newMachine(t)

	m.mustApply("claude", payloadTar(t, firstHash, file("settings.json", `{"theme": "dark"}`)))

	m.assertAbsent(".gemini")
}

func TestCarriedSettingsThatAreNoObjectAreTheApplyErrorAndNoHashIsWritten(t *testing.T) {
	m := newMachine(t)
	real := `{"trustedWorkspaces": ["/srv/app"]}`
	m.write(realSettingsInHome, real)

	result := m.apply("antigravity", payloadTar(t, firstHash, file("settings.json", `["dark"]`)))

	if result.OK || !strings.Contains(result.Error, "~/.gemini/antigravity-cli/settings.json") {
		t.Fatalf("result = %+v; want an error naming the settings file", result)
	}
	m.assertAbsent(appliedHashFile)
	m.assertFile(realSettingsInHome, real)
	m.assertAbsent(realSettingsAside)
	assertState(t, m.applier.States(), "antigravity", nil, text(result.Error))
	if len(m.sleeps) != 2 {
		t.Errorf("slept %d times; want the two pauses between three attempts", len(m.sleeps))
	}
}

func TestAFailedMergeKeepsTheHashOfTheEarlierApply(t *testing.T) {
	m := newMachine(t)
	m.mustApply("antigravity", payloadTar(t, firstHash, file("settings.json", `{"theme": "dark"}`)))

	result := m.apply("antigravity", payloadTar(t, secondHash, file("settings.json", `"dark"`)))

	if result.OK {
		t.Fatal("the apply passed; want the merge failure")
	}
	m.assertFile(appliedHashFile, firstHash+"\n")
	assertState(t, m.applier.States(), "antigravity", text(firstHash), text(result.Error))
	m.assertFile(realSettingsInHome, "{\n  \"theme\": \"dark\"\n}\n")
}
