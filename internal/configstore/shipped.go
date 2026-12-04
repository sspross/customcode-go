package configstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/store"
)

func deployOwnedUnitHolds(unit harness.DeployOwnedUnit, section, path string) bool {
	if unit.Section != section {
		return false
	}
	if unit.IsDirectory {
		return strings.HasPrefix(path, unit.Path)
	}
	return path == unit.Path
}

func IsDeployOwnedIn(section, path string) bool {
	for _, unit := range harness.DeployOwnedUnits() {
		if deployOwnedUnitHolds(unit, section, path) {
			return true
		}
	}
	return false
}

func storedDeployOwned(ctx context.Context, db queryer) (map[File]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT section, path, content FROM config_file")
	if err != nil {
		return nil, fmt.Errorf("list deploy-owned config files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	stored := map[File]string{}
	for rows.Next() {
		var file File
		if err := rows.Scan(&file.Section, &file.Path, &file.Content); err != nil {
			return nil, fmt.Errorf("list deploy-owned config files: %w", err)
		}
		if IsDeployOwnedIn(file.Section, file.Path) {
			stored[File{Section: file.Section, Path: file.Path}] = file.Content
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list deploy-owned config files: %w", err)
	}
	return stored, nil
}

func (s *Store) WriteDeployOwned(ctx context.Context, shipped []File) error {
	for _, file := range shipped {
		if !IsDeployOwnedIn(file.Section, file.Path) {
			return fmt.Errorf("%s in section %s is not in the deploy-owned set", file.Path, file.Section)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin deploy-owned write: %w", err)
	}
	changed, err := writeDeployOwned(ctx, tx, shipped)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit deploy-owned write: %w", err)
	}
	if changed {
		s.storeChanged(ctx)
	}
	return nil
}

func writeDeployOwned(ctx context.Context, tx *sql.Tx, shipped []File) (bool, error) {
	leftover, err := storedDeployOwned(ctx, tx)
	if err != nil {
		return false, err
	}
	changed := false
	for _, file := range shipped {
		key := File{Section: file.Section, Path: file.Path}
		storedContent, isStored := leftover[key]
		delete(leftover, key)
		if isStored && storedContent == file.Content {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO config_file (section, path, content) VALUES (?, ?, ?)
			 ON CONFLICT (section, path) DO UPDATE SET content = excluded.content, source_id = NULL`,
			file.Section, file.Path, file.Content); err != nil {
			return false, fmt.Errorf("write deploy-owned file %s: %w", file.Path, err)
		}
		changed = true
	}
	for unshipped := range leftover {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM config_file WHERE section = ? AND path = ?", unshipped.Section, unshipped.Path); err != nil {
			return false, fmt.Errorf("delete deploy-owned file %s: %w", unshipped.Path, err)
		}
		changed = true
	}
	return changed, nil
}

func isSeeded(ctx context.Context, db queryer, harnessKey string) (bool, error) {
	var found int
	err := db.QueryRowContext(ctx, "SELECT 1 FROM seeded_harness WHERE harness_key = ?", harnessKey).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up the seed marker of %s: %w", harnessKey, err)
	}
	return true, nil
}

func (s *Store) SeedOnce(ctx context.Context, harnessKey string, seeds []File) error {
	if _, known := harness.ByKey(harnessKey); !known {
		return fmt.Errorf("%s is not a Harness", harnessKey)
	}
	for _, seed := range seeds {
		if seed.Section != harnessKey {
			return fmt.Errorf("seed %s is in section %s, not in %s", seed.Path, seed.Section, harnessKey)
		}
	}
	seeded, err := isSeeded(ctx, s.db, harnessKey)
	if err != nil {
		return err
	}
	if seeded {
		return nil
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		for _, seed := range seeds {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO config_file (section, path, content) VALUES (?, ?, ?) ON CONFLICT (section, path) DO NOTHING",
				seed.Section, seed.Path, seed.Content); err != nil {
				return fmt.Errorf("seed %s for %s: %w", seed.Path, harnessKey, err)
			}
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO seeded_harness (harness_key, seeded_at) VALUES (?, ?)",
			harnessKey, store.Timestamp(time.Now())); err != nil {
			return fmt.Errorf("mark %s as seeded: %w", harnessKey, err)
		}
		return nil
	})
}
