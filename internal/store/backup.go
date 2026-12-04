package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

const (
	BackupDirectoryName    = "backups"
	keptBackupCount        = 3
	backupFilePrefix       = "customcode-"
	backupFileSuffix       = ".db"
	backupTimestampLayout  = "20060102T150405.000000Z"
	unfinishedBackupSuffix = ".partial"
	backupDirPermissions   = 0o700
)

var (
	backupFileNamePattern      = regexp.MustCompile(`^customcode-[0-9]{8}T[0-9]{6}\.[0-9]{6}Z-.*\.db$`)
	unsafeInFileNamePattern    = regexp.MustCompile(`[^A-Za-z0-9._+-]`)
	unfinishedBackupGlobSuffix = "*" + unfinishedBackupSuffix
)

func backupFileName(writtenBy string, now time.Time) string {
	return backupFilePrefix + now.UTC().Format(backupTimestampLayout) + "-" +
		unsafeInFileNamePattern.ReplaceAllString(writtenBy, "_") + backupFileSuffix
}

func writeBackup(ctx context.Context, db *sql.DB, backupDir, writtenBy string) (string, error) {
	if err := os.MkdirAll(backupDir, backupDirPermissions); err != nil {
		return "", fmt.Errorf("backup directory: %w", err)
	}
	backupPath := filepath.Join(backupDir, backupFileName(writtenBy, time.Now()))
	unfinishedPath := backupPath + unfinishedBackupSuffix
	if err := os.Remove(unfinishedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("back up the database: %w", err)
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", unfinishedPath); err != nil {
		_ = os.Remove(unfinishedPath)
		return "", fmt.Errorf("back up the database: %w", err)
	}
	if err := flushToDisk(unfinishedPath); err != nil {
		_ = os.Remove(unfinishedPath)
		return "", fmt.Errorf("back up the database: %w", err)
	}
	if err := os.Rename(unfinishedPath, backupPath); err != nil {
		_ = os.Remove(unfinishedPath)
		return "", fmt.Errorf("back up the database: %w", err)
	}
	return backupPath, nil
}

func flushToDisk(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func pruneBackups(backupDir string) error {
	unfinished, err := filepath.Glob(filepath.Join(backupDir, unfinishedBackupGlobSuffix))
	if err != nil {
		return fmt.Errorf("prune backups: %w", err)
	}
	for _, path := range unfinished {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prune backups: %w", err)
		}
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return fmt.Errorf("prune backups: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && backupFileNamePattern.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	for len(names) > keptBackupCount {
		if err := os.Remove(filepath.Join(backupDir, names[0])); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("prune backups: %w", err)
		}
		names = names[1:]
	}
	return nil
}
