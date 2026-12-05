package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	migrationFileSuffix   = ".sql"
	busyRetryDelayMS      = 20
	sqlitePrimaryCodeMask = 0xff
)

var (
	ErrDatabaseNewerThanBinary = errors.New("the database is newer than this binary")
	migrationFileNamePattern   = regexp.MustCompile(`^[0-9]{12}_[a-z0-9]+(_[a-z0-9]+)*\.sql$`)
)

const bookkeepingSchema = `
CREATE TABLE IF NOT EXISTS schema_migration (
  name TEXT PRIMARY KEY,
  applied_at TEXT NOT NULL,
  app_version TEXT NOT NULL
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS database_stamp (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  app_version TEXT NOT NULL,
  stamped_at TEXT NOT NULL
) STRICT;
`

type migration struct {
	name       string
	statements string
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func loadMigrations(migrationFiles fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, ".")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	migrations := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if !migrationFileNamePattern.MatchString(entry.Name()) {
			return nil, fmt.Errorf("migration file %q is not named <YYYYMMDDHHMM>_<lower_snake_name>.sql", entry.Name())
		}
		statements, err := fs.ReadFile(migrationFiles, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{
			name:       strings.TrimSuffix(entry.Name(), migrationFileSuffix),
			statements: string(statements),
		})
	}
	slices.SortFunc(migrations, func(a, b migration) int { return strings.Compare(a.name, b.name) })
	return migrations, nil
}

func migrate(ctx context.Context, db *sql.DB, backupDir, appVersion string, migrations []migration) error {
	deadline := time.Now().Add(busyTimeoutMS * time.Millisecond)
	for {
		err := migrateOnce(ctx, db, backupDir, appVersion, migrations)
		if !isBusy(err) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(busyRetryDelayMS * time.Millisecond):
		}
	}
}

func isBusy(err error) bool {
	var sqliteError *sqlite.Error
	return errors.As(err, &sqliteError) && sqliteError.Code()&sqlitePrimaryCodeMask == sqlite3.SQLITE_BUSY
}

func migrateOnce(ctx context.Context, db *sql.DB, backupDir, appVersion string, migrations []migration) error {
	pending, err := pendingMigrations(ctx, db, migrations)
	if err != nil {
		return err
	}
	stampedVersion, err := lastWriterVersion(ctx, db)
	if err != nil {
		return err
	}
	if len(pending) == 0 && stampedVersion == appVersion {
		return nil
	}
	transaction, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	backupPath := ""
	backUpWhileWritesAreLockedOut := func(writtenBy string) error {
		backupPath, err = writeBackup(ctx, db, backupDir, writtenBy)
		return err
	}
	if err := applyPending(ctx, transaction, appVersion, migrations, backUpWhileWritesAreLockedOut); err != nil {
		_ = transaction.Rollback()
		removeBackupOfAnUnchangedDatabase(backupPath)
		return err
	}
	if err := transaction.Commit(); err != nil {
		removeBackupOfAnUnchangedDatabase(backupPath)
		return fmt.Errorf("commit migration: %w", err)
	}
	if backupPath == "" {
		return nil
	}
	return pruneBackups(backupDir)
}

func removeBackupOfAnUnchangedDatabase(backupPath string) {
	if backupPath != "" {
		_ = os.Remove(backupPath)
	}
}

func applyPending(
	ctx context.Context, transaction *sql.Tx, appVersion string, migrations []migration, backUp func(writtenBy string) error,
) error {
	writtenBy, err := lastWriterVersion(ctx, transaction)
	if err != nil {
		return err
	}
	if _, err := transaction.ExecContext(ctx, bookkeepingSchema); err != nil {
		return fmt.Errorf("create migration bookkeeping: %w", err)
	}
	pending, err := pendingMigrations(ctx, transaction, migrations)
	if err != nil {
		return err
	}
	if len(pending) > 0 && writtenBy != "" {
		if err := backUp(writtenBy); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Format(storedTimestampLayout)
	for _, next := range pending {
		if _, err := transaction.ExecContext(ctx, next.statements); err != nil {
			return fmt.Errorf("migration %s failed, the database is unchanged: %w", next.name, err)
		}
		if _, err := transaction.ExecContext(ctx,
			"INSERT INTO schema_migration (name, applied_at, app_version) VALUES (?, ?, ?)",
			next.name, now, appVersion); err != nil {
			return fmt.Errorf("record migration %s: %w", next.name, err)
		}
	}
	if _, err := transaction.ExecContext(ctx,
		`INSERT INTO database_stamp (id, app_version, stamped_at) VALUES (1, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET app_version = excluded.app_version, stamped_at = excluded.stamped_at`,
		appVersion, now); err != nil {
		return fmt.Errorf("stamp database: %w", err)
	}
	return nil
}

func pendingMigrations(ctx context.Context, source queryer, migrations []migration) ([]migration, error) {
	applied, err := appliedMigrationNames(ctx, source)
	if err != nil {
		return nil, err
	}
	known := make([]string, 0, len(migrations))
	for _, each := range migrations {
		known = append(known, each.name)
	}
	for _, name := range applied {
		if !slices.Contains(known, name) {
			lastWriter, err := lastWriterVersion(ctx, source)
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf(
				"%w: it holds the migration %s, which this binary does not know; it was last written by version %s; start the newer binary instead",
				ErrDatabaseNewerThanBinary, name, lastWriter)
		}
	}
	pending := make([]migration, 0, len(migrations))
	for _, each := range migrations {
		if !slices.Contains(applied, each.name) {
			pending = append(pending, each)
		}
	}
	return pending, nil
}

func tableExists(ctx context.Context, source queryer, table string) (bool, error) {
	var count int
	err := source.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?", table).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("read database schema: %w", err)
	}
	return count > 0, nil
}

func appliedMigrationNames(ctx context.Context, source queryer) ([]string, error) {
	exists, err := tableExists(ctx, source, "schema_migration")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := source.QueryContext(ctx, "SELECT name FROM schema_migration ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("read applied migrations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("read applied migrations: %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read applied migrations: %w", err)
	}
	return names, nil
}

func lastWriterVersion(ctx context.Context, source queryer) (string, error) {
	exists, err := tableExists(ctx, source, "database_stamp")
	if err != nil || !exists {
		return "", err
	}
	var appVersion string
	err = source.QueryRowContext(ctx, "SELECT app_version FROM database_stamp WHERE id = 1").Scan(&appVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read database stamp: %w", err)
	}
	return appVersion, nil
}

func latestName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return slices.Max(names)
}
