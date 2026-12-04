package store_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	createNotes   = "CREATE TABLE note (id INTEGER PRIMARY KEY, body TEXT NOT NULL);"
	createLabels  = "CREATE TABLE label (id INTEGER PRIMARY KEY, name TEXT NOT NULL);"
	brokenHalfway = "CREATE TABLE half (id INTEGER PRIMARY KEY); INSERT INTO half (id) VALUES (1); INSERT INTO missing_table (id) VALUES (1);"
)

func migrationFiles(files map[string]string) fstest.MapFS {
	mapped := fstest.MapFS{}
	for name, statements := range files {
		mapped[name] = &fstest.MapFile{Data: []byte(statements)}
	}
	return mapped
}

func openAndClose(t *testing.T, dataDir, appVersion string, files map[string]string) {
	t.Helper()
	opened, err := store.OpenWithMigrations(context.Background(), dataDir, appVersion, migrationFiles(files))
	if err != nil {
		t.Fatalf("OpenWithMigrations: %v", err)
	}
	if err := opened.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func tableNames(t *testing.T, opened *store.Store) []string {
	t.Helper()
	rows, err := opened.DB().QueryContext(context.Background(),
		"SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("list tables: %v", err)
	}
	return names
}

func TestAMigrationThatFailsMidwayLeavesTheDatabaseFileByteIdentical(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})
	before := readDatabaseFile(t, dataDir)

	_, err := store.OpenWithMigrations(context.Background(), dataDir, "1.1.0", migrationFiles(map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
		"202603010000_broken.sql": brokenHalfway,
	}))

	if err == nil {
		t.Fatal("Open succeeded with a failing migration")
	}
	wantPrefix := "migration 202603010000_broken failed, the database is unchanged: "
	if !strings.HasPrefix(err.Error(), wantPrefix) || !strings.Contains(err.Error(), "missing_table") {
		t.Fatalf("err = %q, want prefix %q and the SQLite error naming missing_table", err, wantPrefix)
	}
	if !bytes.Equal(before, readDatabaseFile(t, dataDir)) {
		t.Fatal("the failed migration changed the database file")
	}
}

func TestAfterAFailedMigrationTheOldBinaryStillOpensTheDatabaseAtItsOldVersion(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})
	_, _ = store.OpenWithMigrations(context.Background(), dataDir, "1.1.0", migrationFiles(map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
		"202603010000_broken.sql": brokenHalfway,
	}))

	reopened, err := store.OpenWithMigrations(context.Background(), dataDir, "1.0.0",
		migrationFiles(map[string]string{"202601010000_notes.sql": createNotes}))
	if err != nil {
		t.Fatalf("reopen with the old binary: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	schemaVersion, _ := reopened.SchemaVersion(context.Background())
	lastWriter, _ := reopened.LastWriterVersion(context.Background())
	if schemaVersion != "202601010000_notes" || lastWriter != "1.0.0" {
		t.Fatalf("schema version = %q, last writer = %q; want 202601010000_notes and 1.0.0", schemaVersion, lastWriter)
	}
	want := []string{"database_stamp", "note", "schema_migration"}
	if got := tableNames(t, reopened); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tables = %v, want %v", got, want)
	}
}

func TestADatabaseHoldingAMigrationTheBinaryDoesNotKnowIsRefused(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "2.0.0", map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
	})
	before := readDatabaseFile(t, dataDir)

	_, err := store.OpenWithMigrations(context.Background(), dataDir, "1.0.0",
		migrationFiles(map[string]string{"202601010000_notes.sql": createNotes}))

	if !errors.Is(err, store.ErrDatabaseNewerThanBinary) {
		t.Fatalf("err = %v, want ErrDatabaseNewerThanBinary", err)
	}
	want := "the database is newer than this binary: it holds the migration 202602010000_labels, " +
		"which this binary does not know; it was last written by version 2.0.0; start the newer binary instead"
	if err.Error() != want {
		t.Fatalf("err = %q, want %q", err, want)
	}
	if !bytes.Equal(before, readDatabaseFile(t, dataDir)) {
		t.Fatal("the refused start changed the database file")
	}
}

func TestAnOlderDatabaseUpgradesDirectlyAcrossSeveralMigrations(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})

	upgraded, err := store.OpenWithMigrations(context.Background(), dataDir, "3.0.0", migrationFiles(map[string]string{
		"202601010000_notes.sql":   createNotes,
		"202602010000_labels.sql":  createLabels,
		"202603010000_pinned.sql":  "ALTER TABLE note ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;",
		"202604010000_colours.sql": "ALTER TABLE label ADD COLUMN colour TEXT NOT NULL DEFAULT '';",
	}))
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	defer func() { _ = upgraded.Close() }()

	schemaVersion, _ := upgraded.SchemaVersion(context.Background())
	lastWriter, _ := upgraded.LastWriterVersion(context.Background())
	if schemaVersion != "202604010000_colours" || lastWriter != "3.0.0" {
		t.Fatalf("schema version = %q, last writer = %q; want 202604010000_colours and 3.0.0", schemaVersion, lastWriter)
	}
	if _, err := upgraded.DB().ExecContext(context.Background(),
		"INSERT INTO label (name, colour) VALUES ('a', 'red'); INSERT INTO note (body, pinned) VALUES ('b', 1)"); err != nil {
		t.Fatalf("write to the upgraded tables: %v", err)
	}
}

func TestAMigrationMergedLaterWithAnEarlierNameIsStillApplied(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202602010000_labels.sql": createLabels})

	merged, err := store.OpenWithMigrations(context.Background(), dataDir, "1.0.0", migrationFiles(map[string]string{
		"202601010000_notes.sql":  createNotes,
		"202602010000_labels.sql": createLabels,
	}))
	if err != nil {
		t.Fatalf("open with the merged migration: %v", err)
	}
	defer func() { _ = merged.Close() }()

	want := []string{"database_stamp", "label", "note", "schema_migration"}
	if got := tableNames(t, merged); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tables = %v, want %v", got, want)
	}
}

func TestADifferentAppVersionWithNothingPendingIsRecordedAsTheLastWriter(t *testing.T) {
	dataDir := t.TempDir()
	openAndClose(t, dataDir, "1.0.0", map[string]string{"202601010000_notes.sql": createNotes})

	reopened, err := store.OpenWithMigrations(context.Background(), dataDir, "1.0.1",
		migrationFiles(map[string]string{"202601010000_notes.sql": createNotes}))
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	lastWriter, _ := reopened.LastWriterVersion(context.Background())
	if lastWriter != "1.0.1" {
		t.Fatalf("last writer = %q, want 1.0.1", lastWriter)
	}
}

func TestAMigrationFileOutsideTheNamingSchemeIsRefused(t *testing.T) {
	for _, fileName := range []string{"0002_labels.sql", "202602010000-labels.sql", "202602010000_Labels.sql", "202602010000_labels.txt"} {
		_, err := store.OpenWithMigrations(context.Background(), t.TempDir(), "1.0.0",
			migrationFiles(map[string]string{fileName: createLabels}))

		want := `migration file "` + fileName + `" is not named <YYYYMMDDHHMM>_<lower_snake_name>.sql`
		if err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", fileName, err, want)
		}
	}
}
