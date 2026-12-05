package agentconfig_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/store"
)

var carriedPaths = []string{
	"antigravity/AGENTS.md",
	"antigravity/rules/customcode.md",
	"antigravity/settings.json",
	"claude/CLAUDE.md",
	"claude/CUSTOMCODE.md",
	"claude/settings.json",
	"codex/AGENTS.md",
	"codex/CUSTOMCODE.md",
	"codex/config.toml",
	"opencode/AGENTS.md",
	"opencode/CUSTOMCODE.md",
	"opencode/opencode.json",
	"pi/AGENTS.md",
	"pi/APPEND_SYSTEM.md",
	"pi/settings.json",
	"shared/skills/customcode-notebook/SKILL.md",
	"shared/skills/customcode-parcel/SKILL.md",
}

func carriedFile(t *testing.T, treePath string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("tree", filepath.FromSlash(treePath)))
	if err != nil {
		t.Fatalf("read %s: %v", treePath, err)
	}
	return string(content)
}

func carriedRows(t *testing.T) []string {
	t.Helper()
	rows := []string{}
	for _, treePath := range carriedPaths {
		section, path, _ := strings.Cut(treePath, "/")
		rows = append(rows, section+" "+path+" = "+carriedFile(t, treePath))
	}
	slices.Sort(rows)
	return rows
}

type server struct {
	config  *configstore.Store
	db      *sql.DB
	changes int
}

func startServer(t *testing.T, dataDir string) *server {
	t.Helper()
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	started := &server{config: configstore.New(opened), db: opened.DB()}
	started.config.OnChange(func(context.Context) { started.changes++ })
	if err := agentconfig.WriteToStore(context.Background(), started.config); err != nil {
		t.Fatalf("WriteToStore: %v", err)
	}
	return started
}

func (s *server) rows(t *testing.T) []string {
	t.Helper()
	files, err := s.config.Files(context.Background())
	if err != nil {
		t.Fatalf("Files: %v", err)
	}
	rows := []string{}
	for _, file := range files {
		rows = append(rows, file.Section+" "+file.Path+" = "+file.Content)
	}
	slices.Sort(rows)
	return rows
}

func (s *server) content(t *testing.T, section, path string) string {
	t.Helper()
	file, found, err := s.config.File(context.Background(), path, section)
	if err != nil {
		t.Fatalf("File(%s, %s): %v", section, path, err)
	}
	if !found {
		t.Fatalf("no row %s %s", section, path)
	}
	return file.Content
}

func TestTheEmbeddedTreeHoldsExactlyTheCarriedFiles(t *testing.T) {
	shipped, err := agentconfig.Load(agentconfig.Tree())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var loaded []string
	for _, file := range shipped.DeployOwned {
		loaded = append(loaded, file.Section+"/"+file.Path)
	}
	for _, seeds := range shipped.Seeds {
		for _, file := range seeds {
			loaded = append(loaded, file.Section+"/"+file.Path)
		}
	}
	slices.Sort(loaded)
	if !slices.Equal(loaded, carriedPaths) {
		t.Fatalf("embedded files:\n got  %q\n want %q", loaded, carriedPaths)
	}
}

func TestTheEmbeddedTreeSplitsIntoTheDeployOwnedSetAndTheSeeds(t *testing.T) {
	shipped, err := agentconfig.Load(agentconfig.Tree())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var deployOwned []string
	for _, file := range shipped.DeployOwned {
		deployOwned = append(deployOwned, file.Section+"/"+file.Path)
	}
	slices.Sort(deployOwned)
	wantDeployOwned := []string{
		"antigravity/rules/customcode.md",
		"claude/CUSTOMCODE.md",
		"codex/CUSTOMCODE.md",
		"opencode/CUSTOMCODE.md",
		"pi/APPEND_SYSTEM.md",
		"shared/skills/customcode-notebook/SKILL.md",
		"shared/skills/customcode-parcel/SKILL.md",
	}
	if !slices.Equal(deployOwned, wantDeployOwned) {
		t.Errorf("deploy-owned files:\n got  %q\n want %q", deployOwned, wantDeployOwned)
	}
	seeds := map[string][]string{}
	for section, files := range shipped.Seeds {
		for _, file := range files {
			seeds[section] = append(seeds[section], file.Path)
		}
		slices.Sort(seeds[section])
	}
	wantSeeds := map[string][]string{
		"claude":      {"CLAUDE.md", "settings.json"},
		"pi":          {"AGENTS.md", "settings.json"},
		"opencode":    {"AGENTS.md", "opencode.json"},
		"codex":       {"AGENTS.md", "config.toml"},
		"antigravity": {"AGENTS.md", "settings.json"},
	}
	if !reflect.DeepEqual(seeds, wantSeeds) {
		t.Errorf("seeds:\n got  %v\n want %v", seeds, wantSeeds)
	}
}

func TestAFileThatIsNeitherDeployOwnedNorADeclaredSeedFailsTheLoad(t *testing.T) {
	for _, stray := range []string{
		"claude/statusline.py",
		"pi/CUSTOMCODE.md",
		"shared/CLAUDE.md",
		"shared/skills/tdd/SKILL.md",
		"gemini/AGENTS.md",
		"README.md",
	} {
		_, err := agentconfig.Load(fstest.MapFS{
			"claude/CLAUDE.md": {Data: []byte("seed")},
			stray:              {Data: []byte("stray")},
		})
		if err == nil {
			t.Errorf("Load accepted %s", stray)
		}
	}
}

func TestAFreshDatabaseHoldsTheEmbeddedSet(t *testing.T) {
	started := startServer(t, t.TempDir())

	if got, want := started.rows(t), carriedRows(t); !slices.Equal(got, want) {
		t.Fatalf("stored rows:\n got  %q\n want %q", got, want)
	}
}

func TestASecondStartChangesNothing(t *testing.T) {
	dataDir := t.TempDir()
	first := startServer(t, dataDir)
	afterFirstStart := first.rows(t)

	second := startServer(t, dataDir)

	if got := second.rows(t); !slices.Equal(got, afterFirstStart) {
		t.Fatalf("stored rows after the second start:\n got  %q\n want %q", got, afterFirstStart)
	}
	if second.changes != 0 {
		t.Fatalf("the second start reported %d store changes, want 0", second.changes)
	}
}

func TestAUserEditToASeedSurvivesARestart(t *testing.T) {
	dataDir := t.TempDir()
	first := startServer(t, dataDir)
	if err := first.config.Save(context.Background(), "CLAUDE.md", "my own instructions", "claude"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := first.config.Delete(context.Background(), "AGENTS.md", "pi"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	second := startServer(t, dataDir)

	if got := second.content(t, "claude", "CLAUDE.md"); got != "my own instructions" {
		t.Errorf("CLAUDE.md after the restart = %q", got)
	}
	if _, found, err := second.config.File(context.Background(), "AGENTS.md", "pi"); err != nil || found {
		t.Errorf("the deleted seed came back (found %v, error %v)", found, err)
	}
}

func TestADeployOwnedRowEditedInTheDatabaseIsRestoredAtStart(t *testing.T) {
	dataDir := t.TempDir()
	first := startServer(t, dataDir)
	if _, err := first.db.ExecContext(context.Background(),
		"UPDATE config_file SET content = 'edited' WHERE section = 'claude' AND path = 'CUSTOMCODE.md'"); err != nil {
		t.Fatalf("edit the row: %v", err)
	}
	if _, err := first.db.ExecContext(context.Background(),
		"DELETE FROM config_file WHERE section = 'shared' AND path = 'skills/customcode-parcel/SKILL.md'"); err != nil {
		t.Fatalf("delete the row: %v", err)
	}

	second := startServer(t, dataDir)

	if got, want := second.rows(t), carriedRows(t); !slices.Equal(got, want) {
		t.Fatalf("stored rows:\n got  %q\n want %q", got, want)
	}
	if second.changes != 1 {
		t.Fatalf("the restoring start reported %d store changes, want 1", second.changes)
	}
}

func TestADeployOwnedRowTheReleaseNoLongerShipsIsDeletedAtStart(t *testing.T) {
	dataDir := t.TempDir()
	first := startServer(t, dataDir)
	if _, err := first.db.ExecContext(context.Background(),
		"INSERT INTO config_file (section, path, content) VALUES ('shared', 'skills/customcode-notebook/old.md', 'old')"); err != nil {
		t.Fatalf("insert the row: %v", err)
	}

	second := startServer(t, dataDir)

	if got, want := second.rows(t), carriedRows(t); !slices.Equal(got, want) {
		t.Fatalf("stored rows:\n got  %q\n want %q", got, want)
	}
}

var textsThatLeftTheCarriedFiles = map[string]*regexp.Regexp{
	"the reporter script":            regexp.MustCompile(`(?i)statusline\.py`),
	"the gh-only rule":               regexp.MustCompile(`(?i)over HTTPS|\bgh\b|ssh`),
	"the note type":                  regexp.MustCompile(`(?i)\bnotes?\b`),
	"the deploy":                     regexp.MustCompile(`(?i)deploy`),
	"Python":                         regexp.MustCompile(`(?i)python`),
	"a preference no feature needs":  regexp.MustCompile(`(?i)autoupdate|"share"|"theme"|"permissions"|quietStartup|collapseChangelog|enableInstallTelemetry|\$schema|\$comment`),
	"a host that is not the example": regexp.MustCompile(`(?i)\.ts\.net|tailnet|localhost`),
}

func TestNoCarriedFileHoldsTextTheSpecRemoved(t *testing.T) {
	for _, treePath := range carriedPaths {
		content := carriedFile(t, treePath)
		for what, pattern := range textsThatLeftTheCarriedFiles {
			if found := pattern.FindString(content); found != "" {
				t.Errorf("%s still names %s: %q", treePath, what, found)
			}
		}
	}
}

func TestTheNotebookSkillOffersTodosAndPromptsOnly(t *testing.T) {
	skill := carriedFile(t, "shared/skills/customcode-notebook/SKILL.md")
	typePattern := regexp.MustCompile(`"type": "([a-z]+)"`)
	var types []string
	for _, match := range typePattern.FindAllStringSubmatch(skill, -1) {
		if !slices.Contains(types, match[1]) {
			types = append(types, match[1])
		}
	}
	if want := []string{"todo", "prompt"}; !slices.Equal(types, want) {
		t.Fatalf("item types in the skill's requests = %v, want %v", types, want)
	}
}

func seededSettings(t *testing.T, treePath string) map[string]any {
	t.Helper()
	var settings map[string]any
	if err := json.Unmarshal([]byte(carriedFile(t, treePath)), &settings); err != nil {
		t.Fatalf("%s: %v", treePath, err)
	}
	return settings
}

func TestASeededSettingsFileHoldsOnlyKeysACustomcodeFeatureNeeds(t *testing.T) {
	expected := map[string]map[string]any{
		"claude/settings.json": {
			"tui": "default",
			"statusLine": map[string]any{
				"type":            "command",
				"command":         "~/.customcode/outpost/outpost statusline --harness claude",
				"refreshInterval": float64(10),
			},
		},
		"pi/settings.json": {},
		"opencode/opencode.json": {
			"instructions": []any{"~/.customcode/opencode/CUSTOMCODE.md"},
		},
		"antigravity/settings.json": {
			"statusLine": map[string]any{
				"type":    "command",
				"command": "~/.customcode/outpost/outpost statusline --harness antigravity",
			},
		},
	}
	for treePath, want := range expected {
		if got := seededSettings(t, treePath); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got  %v\n want %v", treePath, got, want)
		}
	}
}

func TestCodexIsSeededWithoutAnyKey(t *testing.T) {
	for _, line := range strings.Split(carriedFile(t, "codex/config.toml"), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			t.Errorf("codex/config.toml holds a line that is not a remark: %q", line)
		}
	}
}

func TestTheInstructionsOfAReportingHarnessNameItsReporterCommand(t *testing.T) {
	for treePath, command := range map[string]string{
		"claude/CUSTOMCODE.md":            "`~/.customcode/outpost/outpost statusline --harness claude`",
		"antigravity/rules/customcode.md": "`~/.customcode/outpost/outpost statusline --harness antigravity`",
	} {
		if !strings.Contains(carriedFile(t, treePath), command) {
			t.Errorf("%s does not name %s", treePath, command)
		}
	}
}
