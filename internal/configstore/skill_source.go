package configstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	NoSuchSkillSourceSentence = "No such skill source."

	alreadyImportedSentence  = "%s is already imported. Update that source instead, or remove it first."
	occupiedByImportSentence = "These files already exist and are not this import's to replace: %s"
	occupiedByUpdateSentence = "These files already exist and are not this update's to replace: %s"

	skillSourceColumns = "id, owner_repo, tracked_ref, imported_sha, imported_at, picked_skill_names"
)

type SkillSource struct {
	ID               int64
	OwnerRepo        string
	TrackedRef       string
	ImportedSHA      string
	ImportedAt       time.Time
	PickedSkillNames []string
}

type SkillRow struct {
	Path      string
	Section   string
	SourceID  int64
	OwnerRepo string
}

func (r SkillRow) IsImported() bool {
	return r.SourceID != 0
}

type SkillImport struct {
	OwnerRepo        string
	TrackedRef       string
	ImportedSHA      string
	PickedSkillNames []string
	Files            map[string]string
}

type SkillMirror struct {
	MirroredDirectories []string
	Files               map[string]string
	EmptiedSkillNames   []string
	PickedSkillNames    []string
	ImportedSHA         string
}

type MirrorReport struct {
	FilesAdded   int
	FilesUpdated int
	FilesRemoved int
	ImportedSHA  string
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSkillSource(row scanner) (SkillSource, error) {
	var source SkillSource
	var importedAt, pickedNames string
	if err := row.Scan(&source.ID, &source.OwnerRepo, &source.TrackedRef, &source.ImportedSHA, &importedAt, &pickedNames); err != nil {
		return SkillSource{}, err
	}
	moment, err := store.ParseTimestamp(importedAt)
	if err != nil {
		return SkillSource{}, err
	}
	source.ImportedAt = moment
	if err := json.Unmarshal([]byte(pickedNames), &source.PickedSkillNames); err != nil {
		return SkillSource{}, fmt.Errorf("picked skill names of %s: %w", source.OwnerRepo, err)
	}
	return source, nil
}

func (s *Store) SkillSources(ctx context.Context) ([]SkillSource, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+skillSourceColumns+" FROM skill_source ORDER BY owner_repo")
	if err != nil {
		return nil, fmt.Errorf("list skill sources: %w", err)
	}
	defer func() { _ = rows.Close() }()
	sources := []SkillSource{}
	for rows.Next() {
		source, err := scanSkillSource(rows)
		if err != nil {
			return nil, fmt.Errorf("list skill sources: %w", err)
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list skill sources: %w", err)
	}
	return sources, nil
}

func skillSource(ctx context.Context, db queryer, id int64) (SkillSource, bool, error) {
	source, err := scanSkillSource(db.QueryRowContext(ctx, "SELECT "+skillSourceColumns+" FROM skill_source WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return SkillSource{}, false, nil
	}
	if err != nil {
		return SkillSource{}, false, fmt.Errorf("read skill source %d: %w", id, err)
	}
	return source, true, nil
}

func (s *Store) SkillSource(ctx context.Context, id int64) (SkillSource, bool, error) {
	return skillSource(ctx, s.db, id)
}

func skillRows(ctx context.Context, db queryer) ([]SkillRow, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT config_file.path, config_file.section, coalesce(config_file.source_id, 0), coalesce(skill_source.owner_repo, '')
		 FROM config_file LEFT JOIN skill_source ON skill_source.id = config_file.source_id
		 WHERE substr(config_file.path, 1, length(?1)) = ?1
		 ORDER BY config_file.path, config_file.section`, skillsTreePrefix)
	if err != nil {
		return nil, fmt.Errorf("list skill files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := []SkillRow{}
	for rows.Next() {
		var row SkillRow
		if err := rows.Scan(&row.Path, &row.Section, &row.SourceID, &row.OwnerRepo); err != nil {
			return nil, fmt.Errorf("list skill files: %w", err)
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list skill files: %w", err)
	}
	return found, nil
}

func (s *Store) SkillRows(ctx context.Context) ([]SkillRow, error) {
	return skillRows(ctx, s.db)
}

func SkillDirectory(name string) string {
	return skillsTreePrefix + name
}

func pathsOccupying(ctx context.Context, db queryer, directories []string, ownedBySourceID int64) ([]string, error) {
	if len(directories) == 0 {
		return nil, nil
	}
	rows, err := skillRows(ctx, db)
	if err != nil {
		return nil, err
	}
	var occupying []string
	for _, row := range rows {
		if row.IsImported() && row.SourceID == ownedBySourceID {
			continue
		}
		for _, directory := range directories {
			if strings.HasPrefix(row.Path, strings.TrimRight(directory, "/")+"/") {
				occupying = append(occupying, row.Path)
				break
			}
		}
	}
	return slices.Compact(occupying), nil
}

func encodedNames(names []string) (string, error) {
	encoded, err := json.Marshal(append([]string{}, names...))
	if err != nil {
		return "", fmt.Errorf("encode picked skill names: %w", err)
	}
	return string(encoded), nil
}

func insertImportedFile(ctx context.Context, db queryer, sourceID int64, path, content string) error {
	if _, err := db.ExecContext(ctx,
		"INSERT INTO config_file (section, path, content, source_id) VALUES (?, ?, ?, ?)",
		harness.SharedSection, path, content, sourceID); err != nil {
		return fmt.Errorf("insert imported file %s: %w", path, err)
	}
	return nil
}

func (s *Store) ImportSkills(ctx context.Context, incoming SkillImport) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var known int
		err := tx.QueryRowContext(ctx, "SELECT 1 FROM skill_source WHERE owner_repo = ?", incoming.OwnerRepo).Scan(&known)
		if err == nil {
			return refuse(http.StatusConflict, fmt.Sprintf(alreadyImportedSentence, incoming.OwnerRepo))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("look up skill source %s: %w", incoming.OwnerRepo, err)
		}
		directories := []string{}
		for _, name := range incoming.PickedSkillNames {
			directories = append(directories, SkillDirectory(name))
		}
		taken, err := pathsOccupying(ctx, tx, directories, 0)
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return refuse(http.StatusConflict, fmt.Sprintf(occupiedByImportSentence, strings.Join(taken, ", ")))
		}
		names, err := encodedNames(incoming.PickedSkillNames)
		if err != nil {
			return err
		}
		created, err := tx.ExecContext(ctx,
			"INSERT INTO skill_source (owner_repo, tracked_ref, imported_sha, imported_at, picked_skill_names) VALUES (?, ?, ?, ?, ?)",
			incoming.OwnerRepo, incoming.TrackedRef, incoming.ImportedSHA, store.Timestamp(time.Now()), names)
		if err != nil {
			return fmt.Errorf("insert skill source %s: %w", incoming.OwnerRepo, err)
		}
		sourceID, err := created.LastInsertId()
		if err != nil {
			return fmt.Errorf("insert skill source %s: %w", incoming.OwnerRepo, err)
		}
		for path, content := range incoming.Files {
			if err := insertImportedFile(ctx, tx, sourceID, path, content); err != nil {
				return err
			}
		}
		return nil
	})
}

func ownedFiles(ctx context.Context, db queryer, sourceID int64) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT path, content FROM config_file WHERE source_id = ? AND section = ?",
		sourceID, harness.SharedSection)
	if err != nil {
		return nil, fmt.Errorf("list files of skill source %d: %w", sourceID, err)
	}
	defer func() { _ = rows.Close() }()
	owned := map[string]string{}
	for rows.Next() {
		var path, content string
		if err := rows.Scan(&path, &content); err != nil {
			return nil, fmt.Errorf("list files of skill source %d: %w", sourceID, err)
		}
		owned[path] = content
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list files of skill source %d: %w", sourceID, err)
	}
	return owned, nil
}

func isUnderAny(path string, directories []string) bool {
	for _, directory := range directories {
		if strings.HasPrefix(path, directory+"/") {
			return true
		}
	}
	return false
}

func mirror(ctx context.Context, db queryer, source SkillSource, wanted SkillMirror) (MirrorReport, error) {
	report := MirrorReport{ImportedSHA: source.ImportedSHA}
	conflicts, err := pathsOccupying(ctx, db, wanted.MirroredDirectories, source.ID)
	if err != nil {
		return report, err
	}
	if len(conflicts) > 0 {
		return report, refuse(http.StatusConflict, fmt.Sprintf(occupiedByUpdateSentence, strings.Join(conflicts, ", ")))
	}
	owned, err := ownedFiles(ctx, db, source.ID)
	if err != nil {
		return report, err
	}
	for path, content := range wanted.Files {
		stored, isOwned := owned[path]
		switch {
		case !isOwned:
			if err := insertImportedFile(ctx, db, source.ID, path, content); err != nil {
				return report, err
			}
			report.FilesAdded++
		case stored != content:
			if _, err := db.ExecContext(ctx,
				"UPDATE config_file SET content = ? WHERE section = ? AND path = ?", content, harness.SharedSection, path); err != nil {
				return report, fmt.Errorf("update imported file %s: %w", path, err)
			}
			report.FilesUpdated++
		}
	}
	emptied := []string{}
	for _, name := range wanted.EmptiedSkillNames {
		emptied = append(emptied, SkillDirectory(name))
	}
	for path := range owned {
		_, isWanted := wanted.Files[path]
		isStale := isUnderAny(path, wanted.MirroredDirectories) && !isWanted
		if !isStale && !isUnderAny(path, emptied) {
			continue
		}
		if _, err := db.ExecContext(ctx,
			"DELETE FROM config_file WHERE section = ? AND path = ?", harness.SharedSection, path); err != nil {
			return report, fmt.Errorf("delete imported file %s: %w", path, err)
		}
		report.FilesRemoved++
	}
	if wanted.ImportedSHA != "" {
		report.ImportedSHA = wanted.ImportedSHA
	}
	names, err := encodedNames(wanted.PickedSkillNames)
	if err != nil {
		return report, err
	}
	if _, err := db.ExecContext(ctx,
		"UPDATE skill_source SET imported_sha = ?, imported_at = ?, picked_skill_names = ? WHERE id = ?",
		report.ImportedSHA, store.Timestamp(time.Now()), names, source.ID); err != nil {
		return report, fmt.Errorf("update skill source %d: %w", source.ID, err)
	}
	return report, nil
}

func (s *Store) MirrorSkillSource(ctx context.Context, id int64, plan func(recorded SkillSource) (SkillMirror, error)) (MirrorReport, error) {
	var report MirrorReport
	err := s.write(ctx, func(tx *sql.Tx) error {
		source, found, err := skillSource(ctx, tx, id)
		if err != nil {
			return err
		}
		if !found {
			return refuse(http.StatusNotFound, NoSuchSkillSourceSentence)
		}
		wanted, err := plan(source)
		if err != nil {
			return err
		}
		report, err = mirror(ctx, tx, source, wanted)
		return err
	})
	return report, err
}

func (s *Store) RemoveSkillSource(ctx context.Context, id int64) error {
	var removedFiles int64
	err := s.transact(ctx, func(tx *sql.Tx) error {
		files, err := tx.ExecContext(ctx, "DELETE FROM config_file WHERE source_id = ?", id)
		if err != nil {
			return fmt.Errorf("delete files of skill source %d: %w", id, err)
		}
		if removedFiles, err = files.RowsAffected(); err != nil {
			return fmt.Errorf("delete files of skill source %d: %w", id, err)
		}
		sources, err := tx.ExecContext(ctx, "DELETE FROM skill_source WHERE id = ?", id)
		if err != nil {
			return fmt.Errorf("delete skill source %d: %w", id, err)
		}
		removedSources, err := sources.RowsAffected()
		if err != nil {
			return fmt.Errorf("delete skill source %d: %w", id, err)
		}
		if removedSources == 0 {
			return refuse(http.StatusNotFound, NoSuchSkillSourceSentence)
		}
		return nil
	})
	if err == nil && removedFiles > 0 {
		s.storeChanged(ctx)
	}
	return err
}
