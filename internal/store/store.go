package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/sspross/customcode-go/internal/version"
)

const (
	DatabaseFileName      = "customcode.db"
	SettingServerSecret   = "server_secret"
	busyTimeoutMS         = 10000
	dataDirPermissions    = 0o700
	migrationsDirectory   = "migrations"
	sqliteDriverName      = "sqlite"
	storedTimestampLayout = "2006-01-02 15:04:05.000000"
)

//go:embed migrations/*.sql
var embeddedFiles embed.FS

type Store struct {
	db *sql.DB
}

func EmbeddedMigrations() fs.FS {
	migrations, err := fs.Sub(embeddedFiles, migrationsDirectory)
	if err != nil {
		panic(err)
	}
	return migrations
}

func Open(ctx context.Context, dataDir string) (*Store, error) {
	return OpenWithMigrations(ctx, dataDir, version.Version, EmbeddedMigrations())
}

func OpenWithMigrations(ctx context.Context, dataDir, appVersion string, migrationFiles fs.FS) (*Store, error) {
	if dataDir == "" {
		return nil, errors.New("no data directory given")
	}
	migrations, err := loadMigrations(migrationFiles)
	if err != nil {
		return nil, err
	}
	absoluteDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("data directory %s: %w", dataDir, err)
	}
	if err := os.MkdirAll(absoluteDataDir, dataDirPermissions); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	db, err := sql.Open(sqliteDriverName, dataSourceName(filepath.Join(absoluteDataDir, DatabaseFileName)))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := migrate(ctx, db, filepath.Join(absoluteDataDir, BackupDirectoryName), appVersion, migrations); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func dataSourceName(databasePath string) string {
	parameters := url.Values{}
	parameters.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", busyTimeoutMS))
	parameters.Add("_pragma", "journal_mode(WAL)")
	parameters.Add("_pragma", "synchronous(NORMAL)")
	parameters.Add("_pragma", "foreign_keys(1)")
	parameters.Add("_pragma", "temp_store(MEMORY)")
	parameters.Set("_txlock", "immediate")
	return "file:" + (&url.URL{Path: databasePath}).EscapedPath() + "?" + parameters.Encode()
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) SchemaVersion(ctx context.Context) (string, error) {
	applied, err := appliedMigrationNames(ctx, s.db)
	if err != nil {
		return "", err
	}
	return latestName(applied), nil
}

func (s *Store) LastWriterVersion(ctx context.Context) (string, error) {
	return lastWriterVersion(ctx, s.db)
}

func (s *Store) Setting(ctx context.Context, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM setting WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read setting %s: %w", key, err)
	}
	return value, true, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
		key, value)
	if err != nil {
		return fmt.Errorf("write setting %s: %w", key, err)
	}
	return nil
}
