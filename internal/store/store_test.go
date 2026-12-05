package store_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/store"
)

func openStore(t *testing.T, dataDir string) *store.Store {
	t.Helper()
	opened, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("Open(%s): %v", dataDir, err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return opened
}

func TestOpenCreatesTheDatabaseInAFreshDataDirectoryAtTheLatestSchemaVersion(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")

	opened := openStore(t, dataDir)

	schemaVersion, err := opened.SchemaVersion(context.Background())
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if newest := newestMigrationFileName(t); schemaVersion != newest {
		t.Fatalf("schema version = %q, want %q", schemaVersion, newest)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "customcode.db")); err != nil {
		t.Fatalf("database file: %v", err)
	}
}

func readDatabaseFile(t *testing.T, dataDir string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dataDir, "customcode.db"))
	if err != nil {
		t.Fatalf("read database file: %v", err)
	}
	return content
}

func TestASecondStartLeavesTheDatabaseFileUnchanged(t *testing.T) {
	dataDir := t.TempDir()
	first, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	afterFirstStart := readDatabaseFile(t, dataDir)

	second, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	if !bytes.Equal(afterFirstStart, readDatabaseFile(t, dataDir)) {
		t.Fatal("the second start changed the database file")
	}
}

func TestOpenTurnsForeignKeysOn(t *testing.T) {
	opened := openStore(t, t.TempDir())

	_, err := opened.DB().ExecContext(context.Background(),
		"INSERT INTO web_session (token_hash, account_id, created_at, last_used_at) VALUES ('h', 1, 'now', 'now')")

	if err == nil || !strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		t.Fatalf("insert of a session without an account: err = %v, want a foreign key failure", err)
	}
}

func TestTheServerSecretIsGeneratedOnceAndSurvivesARestart(t *testing.T) {
	dataDir := t.TempDir()
	first, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	generated, found, err := first.Setting(context.Background(), store.SettingServerSecret)
	if err != nil || !found {
		t.Fatalf("Setting: found = %v, err = %v", found, err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(generated) {
		t.Fatalf("server secret = %q, want 64 lower-case hex digits", generated)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	afterRestart, _, err := openStore(t, dataDir).Setting(context.Background(), store.SettingServerSecret)

	if err != nil {
		t.Fatalf("Setting after restart: %v", err)
	}
	if afterRestart != generated {
		t.Fatal("the server secret changed across a restart")
	}
}

func TestTwoFreshDataDirectoriesGetDifferentServerSecrets(t *testing.T) {
	one, _, _ := openStore(t, t.TempDir()).Setting(context.Background(), store.SettingServerSecret)
	other, _, _ := openStore(t, t.TempDir()).Setting(context.Background(), store.SettingServerSecret)

	if one == other {
		t.Fatalf("both data directories hold the server secret %q", one)
	}
}

func TestASettingThatWasWrittenIsReadBackAndAnUnknownOneIsReportedMissing(t *testing.T) {
	opened := openStore(t, t.TempDir())

	if err := opened.SetSetting(context.Background(), "url", "https://customcode.example.com"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := opened.SetSetting(context.Background(), "url", "https://other.example"); err != nil {
		t.Fatalf("SetSetting again: %v", err)
	}

	value, found, err := opened.Setting(context.Background(), "url")
	if err != nil || !found || value != "https://other.example" {
		t.Fatalf("Setting(url) = %q, %v, %v; want the second value", value, found, err)
	}
	_, found, err = opened.Setting(context.Background(), "absent")
	if err != nil || found {
		t.Fatalf("Setting(absent): found = %v, err = %v; want missing", found, err)
	}
}

func TestOpenWithoutADataDirectoryIsRefused(t *testing.T) {
	_, err := store.Open(context.Background(), "")

	if err == nil || err.Error() != "no data directory given" {
		t.Fatalf("err = %v, want %q", err, "no data directory given")
	}
}

func newestMigrationFileName(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("migration files: %v (%v)", files, err)
	}
	slices.Sort(files)
	return strings.TrimSuffix(filepath.Base(files[len(files)-1]), ".sql")
}
