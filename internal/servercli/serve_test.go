package servercli_test

import (
	"bytes"
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	_ "modernc.org/sqlite"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/servercli"
	"github.com/sspross/customcode-go/internal/store"
)

func runServer(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := cli.Run("customcode", servercli.Commands(), args, &stdout, &stderr)
	return exitCode, stdout.String(), stderr.String()
}

func serveUntilStopped(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("CUSTOMCODE_LISTEN", "")
	t.Setenv("CUSTOMCODE_PORT", "0")
	t.Setenv("CUSTOMCODE_URL", "")
	alreadyStopped, stop := context.WithCancel(context.Background())
	stop()
	var stdout, stderr bytes.Buffer
	exitCode := servercli.Serve(alreadyStopped, args, &stdout, &stderr)
	return exitCode, stdout.String(), stderr.String()
}

func TestServeCreatesTheDatabaseInTheDataDirectoryGivenByTheFlag(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	dataDir := filepath.Join(t.TempDir(), "data")

	exitCode, _, stderr := serveUntilStopped(t, "--data-dir", dataDir)

	if exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "customcode.db")); err != nil {
		t.Fatalf("database file: %v", err)
	}
}

func TestServeTakesTheDataDirectoryFromTheEnvironmentAndTheFlagWins(t *testing.T) {
	fromEnvironment := filepath.Join(t.TempDir(), "from-environment")
	fromFlag := filepath.Join(t.TempDir(), "from-flag")
	t.Setenv("CUSTOMCODE_DATA_DIR", fromEnvironment)

	if exitCode, _, stderr := serveUntilStopped(t); exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	if _, err := os.Stat(filepath.Join(fromEnvironment, "customcode.db")); err != nil {
		t.Fatalf("database file from the environment setting: %v", err)
	}

	if exitCode, _, stderr := serveUntilStopped(t, "--data-dir", fromFlag); exitCode != 0 {
		t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
	}
	if _, err := os.Stat(filepath.Join(fromFlag, "customcode.db")); err != nil {
		t.Fatalf("database file from the flag: %v", err)
	}
}

func TestServeWithoutADataDirectoryIsAUsageError(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "")

	exitCode, _, stderr := serveUntilStopped(t)

	want := "customcode serve: no data directory given: pass --data-dir or set CUSTOMCODE_DATA_DIR\n"
	if exitCode != 2 || stderr != want {
		t.Fatalf("exit code = %d, stderr = %q; want 2 and %q", exitCode, stderr, want)
	}
}

func TestServeWritesNothingOutsideTheDataDirectory(t *testing.T) {
	readOnlyHome := filepath.Join(t.TempDir(), "home")
	if err := os.Mkdir(readOnlyHome, 0o500); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Setenv("HOME", readOnlyHome)
	t.Setenv("TMPDIR", readOnlyHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	dataDir := filepath.Join(t.TempDir(), "data")
	t.Chdir(readOnlyHome)

	for range 2 {
		if exitCode, _, stderr := serveUntilStopped(t, "--data-dir", dataDir); exitCode != 0 {
			t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
		}
	}

	entries, err := os.ReadDir(readOnlyHome)
	if err != nil {
		t.Fatalf("read home: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("the server wrote %d entries into the home directory, first: %s", len(entries), entries[0].Name())
	}
}

func TestServeStopsWithTheErrorWhenAMigrationFailsAndLeavesTheFileUntouched(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	dataDir := t.TempDir()
	databasePath := filepath.Join(dataDir, "customcode.db")
	foreign, err := sql.Open("sqlite", databasePath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := foreign.Exec("PRAGMA journal_mode = WAL; CREATE TABLE setting (unrelated TEXT)"); err != nil {
		t.Fatalf("create the conflicting table: %v", err)
	}
	if err := foreign.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	before, err := os.ReadFile(databasePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	exitCode, _, stderr := serveUntilStopped(t, "--data-dir", dataDir)

	wantPrefix := "customcode serve: migration 202612041214_stage_2_tables failed, the database is unchanged: "
	if exitCode != 1 || !strings.HasPrefix(stderr, wantPrefix) || !strings.Contains(stderr, "table setting already exists") {
		t.Fatalf("exit code = %d, stderr = %q; want 1 and prefix %q", exitCode, stderr, wantPrefix)
	}
	after, err := os.ReadFile(databasePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the failed start changed the database file")
	}
}

func TestServeRefusesADatabaseWrittenByANewerBinary(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	dataDir := t.TempDir()
	newerMigrations := fstest.MapFS{
		"209901010000_from_the_future.sql": &fstest.MapFile{Data: []byte("CREATE TABLE future (id INTEGER PRIMARY KEY);")},
	}
	embedded := store.EmbeddedMigrations()
	names, err := fs.Glob(embedded, "*.sql")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	for _, name := range names {
		content, err := fs.ReadFile(embedded, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		newerMigrations[name] = &fstest.MapFile{Data: content}
	}
	newer, err := store.OpenWithMigrations(context.Background(), dataDir, "99.0.0", newerMigrations)
	if err != nil {
		t.Fatalf("open as the newer binary: %v", err)
	}
	if err := newer.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	exitCode, _, stderr := serveUntilStopped(t, "--data-dir", dataDir)

	want := "customcode serve: the database is newer than this binary: it holds the migration " +
		"209901010000_from_the_future, which this binary does not know; it was last written by version 99.0.0; " +
		"start the newer binary instead\n"
	if exitCode != 1 || stderr != want {
		t.Fatalf("exit code = %d, stderr = %q; want 1 and %q", exitCode, stderr, want)
	}
}

func TestServeWritesTheShippedConfigDirFilesIntoTheStoreAndASecondStartKeepsThem(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "")
	dataDir := t.TempDir()

	for range 2 {
		if exitCode, _, stderr := serveUntilStopped(t, "--data-dir", dataDir); exitCode != 0 {
			t.Fatalf("exit code = %d, stderr = %q; want 0", exitCode, stderr)
		}
	}

	database, err := sql.Open("sqlite", filepath.Join(dataDir, "customcode.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = database.Close() }()
	var files, seededHarnesses int
	if err := database.QueryRow("SELECT count(*) FROM config_file").Scan(&files); err != nil {
		t.Fatalf("count config files: %v", err)
	}
	if err := database.QueryRow("SELECT count(*) FROM seeded_harness").Scan(&seededHarnesses); err != nil {
		t.Fatalf("count seeded Harnesses: %v", err)
	}
	if files != 17 || seededHarnesses != 5 {
		t.Fatalf("%d config files and %d seeded Harnesses, want 17 and 5", files, seededHarnesses)
	}
}
