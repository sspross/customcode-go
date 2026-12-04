package configstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sspross/customcode-go/internal/store"
)

type ContentGuard func(path, text, section string) string

type File struct {
	Section string
	Path    string
	Content string
}

type Store struct {
	db           *sql.DB
	contentGuard ContentGuard
	changeHooks  []func(ctx context.Context)
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func New(opened *store.Store) *Store {
	return &Store{db: opened.DB()}
}

func (s *Store) OnChange(hook func(ctx context.Context)) {
	s.changeHooks = append(s.changeHooks, hook)
}

func (s *Store) GuardContent(guard ContentGuard) {
	s.contentGuard = guard
}

func (s *Store) contentError(path, text, section string) string {
	if s.contentGuard == nil {
		return ""
	}
	return s.contentGuard(path, text, section)
}

func (s *Store) storeChanged(ctx context.Context) {
	for _, hook := range s.changeHooks {
		hook(ctx)
	}
}

func (s *Store) write(ctx context.Context, change func(tx *sql.Tx) error) error {
	if err := s.transact(ctx, change); err != nil {
		return err
	}
	s.storeChanged(ctx)
	return nil
}

func (s *Store) transact(ctx context.Context, change func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin config store write: %w", err)
	}
	if err := change(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit config store write: %w", err)
	}
	return nil
}

func (s *Store) Files(ctx context.Context) ([]File, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT section, path, content FROM config_file ORDER BY path, section")
	if err != nil {
		return nil, fmt.Errorf("list config files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	files := []File{}
	for rows.Next() {
		var file File
		if err := rows.Scan(&file.Section, &file.Path, &file.Content); err != nil {
			return nil, fmt.Errorf("list config files: %w", err)
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list config files: %w", err)
	}
	return files, nil
}

func (s *Store) File(ctx context.Context, path, section string) (File, bool, error) {
	file := File{Section: section, Path: path}
	err := s.db.QueryRowContext(ctx,
		"SELECT content FROM config_file WHERE section = ? AND path = ?", section, path).Scan(&file.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, fmt.Errorf("read config file %s: %w", path, err)
	}
	return file, true, nil
}

func rowExists(ctx context.Context, db queryer, path, section string) (bool, error) {
	var found int
	err := db.QueryRowContext(ctx,
		"SELECT 1 FROM config_file WHERE section = ? AND path = ?", section, path).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up config file %s: %w", path, err)
	}
	return true, nil
}

func pathsUnder(ctx context.Context, db queryer, prefix, section string) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT path FROM config_file WHERE section = ?1 AND substr(path, 1, length(?2)) = ?2 ORDER BY path",
		section, prefix)
	if err != nil {
		return nil, fmt.Errorf("list config files under %s: %w", prefix, err)
	}
	defer func() { _ = rows.Close() }()
	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("list config files under %s: %w", prefix, err)
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list config files under %s: %w", prefix, err)
	}
	return paths, nil
}
