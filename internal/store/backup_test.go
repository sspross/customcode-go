package store_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/store"
)

const addPinned = "ALTER TABLE note ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;"

var backupStampPattern = regexp.MustCompile(`^customcode-[0-9]{8}T[0-9]{6}\.[0-9]{6}Z-`)

func backupFileNames(t *testing.T, dataDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dataDir, "backups"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("list backups: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func backedUpVersions(t *testing.T, dataDir string) []string {
	t.Helper()
	names := backupFileNames(t, dataDir)
	versions := make([]string, 0, len(names))
	for _, name := range names {
		if !backupStampPattern.MatchString(name) {
			t.Fatalf("backup %q does not start with customcode-<YYYYMMDD>T<HHMMSS>.<ffffff>Z-", name)
		}
		versions = append(versions, backupStampPattern.ReplaceAllString(name, ""))
	}
	return versions
}

func openBackup(t *testing.T, dataDir, backupFileName, appVersion string, files map[string]string) *store.Store {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dataDir, "backups", backupFileName))
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	restoredDataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(restoredDataDir, "customcode.db"), content, 0o600); err != nil {
		t.Fatalf("restore backup: %v", err)
	}
	restored, err := store.OpenWithMigrations(context.Background(), restoredDataDir, appVersion, migrationFiles(files))
	if err != nil {
		t.Fatalf("open the backup: %v", err)
	}
	t.Cleanup(func() { _ = restored.Close() })
	return restored
}

func integrityCheck(t *testing.T, opened *store.Store) string {
	t.Helper()
	var result string
	if err := opened.DB().QueryRowContext(context.Background(), "PRAGMA integrity_check").Scan(&result); err != nil {
		t.Fatalf("integrity check: %v", err)
	}
	return result
}

func TestAFreshDatabaseIsNotBackedUp(t *testing.T) {
	dataDir := t.TempDir()

	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})

	if names := backupFileNames(t, dataDir); len(names) != 0 {
		t.Fatalf("backups = %v, want none", names)
	}
}

func TestAStartWithNothingPendingMakesNoBackup(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})

	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})
	openAndClose(t, dataDir, "1.0.1", map[string]string{"202601010000_notes.sql": createNotes})

	if names := backupFileNames(t, dataDir); len(names) != 0 {
		t.Fatalf("backups = %v, want none", names)
	}
}

func TestAMigrationBacksTheDatabaseUpUnderTheVersionThatLastWroteIt(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})

	openAndClose(t, dataDir, "1.1.0", map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
	})

	versions := backedUpVersions(t, dataDir)
	if strings.Join(versions, ",") != "1.0.0.db" {
		t.Fatalf("backups = %v, want one ending in -1.0.0.db", backupFileNames(t, dataDir))
	}
	backup := openBackup(t, dataDir, backupFileNames(t, dataDir)[0], "1.0.0",
		map[string]string{"202601010000_notes.sql": createNotes})
	schemaVersion, _ := backup.SchemaVersion(context.Background())
	lastWriter, _ := backup.LastWriterVersion(context.Background())
	if schemaVersion != "202601010000_notes" || lastWriter != "1.0.0" {
		t.Fatalf("backup schema version = %q, last writer = %q; want 202601010000_notes and 1.0.0", schemaVersion, lastWriter)
	}
	want := []string{"database_stamp", "note", "schema_migration"}
	if got := tableNames(t, backup); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("backup tables = %v, want %v", got, want)
	}
	if result := integrityCheck(t, backup); result != "ok" {
		t.Fatalf("backup integrity check = %q, want ok", result)
	}
}

func TestOfFourUpgradesInARowTheNewestThreeBackupsRemain(t *testing.T) {
	dataDir := t.TempDir()
	files := map[string]string{"202601010000_notes.sql": createNotes}
	openAndClose(t, dataDir, "1.0.0", files)

	upgrades := []struct{ appVersion, fileName, statements string }{
		{"1.1.0", "202602010000_labels.sql", createLabels},
		{"1.2.0", "202603010000_pinned.sql", addPinned},
		{"1.3.0", "202604010000_colours.sql", "ALTER TABLE label ADD COLUMN colour TEXT NOT NULL DEFAULT '';"},
		{"2.0.0", "202605010000_tags.sql", "CREATE TABLE tag (id INTEGER PRIMARY KEY);"},
	}
	for _, upgrade := range upgrades {
		files[upgrade.fileName] = upgrade.statements
		openAndClose(t, dataDir, upgrade.appVersion, files)
	}

	want := "1.1.0.db,1.2.0.db,1.3.0.db"
	if got := strings.Join(backedUpVersions(t, dataDir), ","); got != want {
		t.Fatalf("backed up versions = %s, want %s", got, want)
	}
}

func TestABackupHoldsWhatIsStillOnlyInTheWriteAheadLog(t *testing.T) {
	dataDir := t.TempDir()
	running, err := store.OpenWithMigrations(context.Background(), dataDir, "1.0.0",
		migrationFiles(map[string]string{"202601010000_notes.sql": createNotes}))
	if err != nil {
		t.Fatalf("OpenWithMigrations: %v", err)
	}
	defer func() { _ = running.Close() }()
	if _, err := running.DB().ExecContext(context.Background(),
		"INSERT INTO note (body) VALUES ('written before the upgrade')"); err != nil {
		t.Fatalf("write: %v", err)
	}
	writeAheadLog, err := os.Stat(filepath.Join(dataDir, "customcode.db-wal"))
	if err != nil || writeAheadLog.Size() == 0 {
		t.Fatalf("the write-ahead log holds nothing (%v), the test would prove nothing", err)
	}

	openAndClose(t, dataDir, "1.1.0", map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_pinned.sql": addPinned,
	})

	names := backupFileNames(t, dataDir)
	if len(names) != 1 {
		t.Fatalf("backups = %v, want one", names)
	}
	backup := openBackup(t, dataDir, names[0], "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})
	var body string
	if err := backup.DB().QueryRowContext(context.Background(), "SELECT body FROM note").Scan(&body); err != nil {
		t.Fatalf("read the note from the backup: %v", err)
	}
	if body != "written before the upgrade" {
		t.Fatalf("note in the backup = %q, want %q", body, "written before the upgrade")
	}
	if result := integrityCheck(t, backup); result != "ok" {
		t.Fatalf("backup integrity check = %q, want ok", result)
	}
}

func TestAFailedMigrationLeavesNoBackupAndKeepsTheEarlierOnes(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})
	openAndClose(t, dataDir, "1.1.0", map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
	})

	for range 4 {
		_, err := store.OpenWithMigrations(context.Background(), dataDir, "1.2.0", migrationFiles(map[string]string{
			"202601010000_notes.sql":  createNotes,
			"202602010000_labels.sql": createLabels,
			"202603010000_broken.sql": brokenHalfway,
		}))
		if err == nil {
			t.Fatal("Open succeeded with a failing migration")
		}
	}

	if got := strings.Join(backedUpVersions(t, dataDir), ","); got != "1.0.0.db" {
		t.Fatalf("backed up versions = %s, want 1.0.0.db", got)
	}
}

func TestAVersionThatIsNoFileNameIsBackedUpUnderASafeName(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "feature/x y", map[string]string{"202601010000_notes.sql": createNotes})

	openAndClose(t, dataDir, "1.0.0", map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
	})

	if got := strings.Join(backedUpVersions(t, dataDir), ","); got != "feature_x_y.db" {
		t.Fatalf("backed up versions = %s, want feature_x_y.db", got)
	}
}
