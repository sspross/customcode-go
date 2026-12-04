package configstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	NoSuchFileSentence      = "No such file in the Config Dir."
	NoSuchDirectorySentence = "No such directory in the Config Dir."
)

type Refused struct {
	Status   int
	Sentence string
}

func (r *Refused) Error() string {
	return r.Sentence
}

func refuse(status int, sentence string) error {
	return &Refused{Status: status, Sentence: sentence}
}

func alreadyExistsSentence(path string) string {
	return path + " already exists in the Config Dir."
}

func machineLocalListing() string {
	names := slices.Sorted(slices.Values(harness.MachineLocalFilenames()))
	for _, name := range slices.Sorted(slices.Values(harness.MachineLocalRootFilenames())) {
		names = append(names, name+" at the root")
	}
	names = append(names, harness.MachineLocalDirPrefixes()...)
	for _, suffix := range harness.MachineLocalSuffixes() {
		names = append(names, "*"+suffix)
	}
	return strings.Join(names, ", ")
}

func storePathError(path string) string {
	if problem := configpath.PathError(path); problem != "" {
		return fmt.Sprintf("'%s' is not a path the Config Dir can hold: %s. "+
			"Paths are relative to the Config Dir's root and separated by '/'.", path, problem)
	}
	if configpath.IsExcluded(path) {
		return fmt.Sprintf("'%s' names content the Config Dir never carries. Every Harness's "+
			"Machine-local state (%s) and bytecode litter are skipped on every Machine, so a row "+
			"here would never arrive.", path, machineLocalListing())
	}
	if name, inSkill := configpath.SkillDirectoryName(path); inSkill {
		if problem := configpath.SkillNameError(name); problem != "" {
			return fmt.Sprintf("'%s' cannot be a skill: %s. %s would carry the directory onto "+
				"every Machine and never offer the command.", name, problem, harness.ClaudeCode.Label)
		}
	}
	return ""
}

func readOnlyReasonIn(ctx context.Context, db queryer, path, section string) (string, error) {
	imported, err := importedSkills(ctx, db)
	if err != nil {
		return "", err
	}
	return ReadOnlyReason(path, section, imported), nil
}

func (s *Store) Save(ctx context.Context, path, text, section string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		exists, err := rowExists(ctx, tx, path, section)
		if err != nil {
			return err
		}
		if !exists {
			return refuse(http.StatusNotFound, NoSuchFileSentence)
		}
		reason, err := readOnlyReasonIn(ctx, tx, path, section)
		if err != nil {
			return err
		}
		if reason != "" {
			return refuse(http.StatusForbidden, reason)
		}
		if problem := s.contentError(path, text, section); problem != "" {
			return refuse(http.StatusUnprocessableEntity, problem)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE config_file SET content = ? WHERE section = ? AND path = ?", text, section, path); err != nil {
			return fmt.Errorf("save config file %s: %w", path, err)
		}
		return nil
	})
}

func firstRowSharingAPayload(ctx context.Context, db queryer, condition, argument, section string) (File, bool, error) {
	var found File
	err := db.QueryRowContext(ctx,
		"SELECT path, section FROM config_file WHERE "+condition+
			" AND (?2 = ?3 OR section IN (?2, ?3)) ORDER BY path, section LIMIT 1",
		argument, section, harness.SharedSection).Scan(&found.Path, &found.Section)
	if errors.Is(err, sql.ErrNoRows) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, fmt.Errorf("look for a path conflict: %w", err)
	}
	return found, true, nil
}

func createPathConflict(ctx context.Context, db queryer, path, section string) (string, error) {
	exists, err := rowExists(ctx, db, path, section)
	if err != nil {
		return "", err
	}
	if exists {
		return alreadyExistsSentence(path), nil
	}
	beneath, found, err := firstRowSharingAPayload(ctx, db,
		"substr(path, 1, length(?1)) = ?1", path+"/", section)
	if err != nil {
		return "", err
	}
	if found {
		return fmt.Sprintf("%s is a directory in the Config Dir (%s), so no file can be stored under that name.",
			path, SectionLabel(beneath.Section)), nil
	}
	segments := strings.Split(path, "/")
	for depth := 1; depth < len(segments); depth++ {
		ancestor := strings.Join(segments[:depth], "/")
		blocking, found, err := firstRowSharingAPayload(ctx, db, "path = ?1", ancestor, section)
		if err != nil {
			return "", err
		}
		if found {
			return fmt.Sprintf("%s is a file in the Config Dir (%s), so nothing can be stored inside it.",
				blocking.Path, SectionLabel(blocking.Section)), nil
		}
	}
	return "", nil
}

func (s *Store) createRow(ctx context.Context, db queryer, path, text, section string) error {
	if !IsSection(section) {
		return refuse(http.StatusUnprocessableEntity,
			fmt.Sprintf("'%s' is not a section of the Config Dir.", section))
	}
	if problem := storePathError(path); problem != "" {
		return refuse(http.StatusUnprocessableEntity, problem)
	}
	reason, err := readOnlyReasonIn(ctx, db, path, section)
	if err != nil {
		return err
	}
	if reason != "" {
		return refuse(http.StatusForbidden, reason)
	}
	if problem := s.contentError(path, text, section); problem != "" {
		return refuse(http.StatusUnprocessableEntity, problem)
	}
	conflict, err := createPathConflict(ctx, db, path, section)
	if err != nil {
		return err
	}
	if conflict != "" {
		return refuse(http.StatusConflict, conflict)
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO config_file (section, path, content) VALUES (?, ?, ?)", section, path, text); err != nil {
		return fmt.Errorf("create config file %s: %w", path, err)
	}
	return nil
}

func (s *Store) Create(ctx context.Context, path, text, section string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return s.createRow(ctx, tx, path, text, section)
	})
}

func (s *Store) Delete(ctx context.Context, path, section string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		reason, err := readOnlyReasonIn(ctx, tx, path, section)
		if err != nil {
			return err
		}
		if reason != "" {
			return refuse(http.StatusForbidden, reason)
		}
		result, err := tx.ExecContext(ctx,
			"DELETE FROM config_file WHERE section = ? AND path = ?", section, path)
		if err != nil {
			return fmt.Errorf("delete config file %s: %w", path, err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("delete config file %s: %w", path, err)
		}
		if deleted == 0 {
			return refuse(http.StatusNotFound, NoSuchFileSentence)
		}
		return nil
	})
}

func (s *Store) DeleteDirectory(ctx context.Context, directory, section string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		prefix := strings.TrimRight(directory, "/") + "/"
		paths, err := pathsUnder(ctx, tx, prefix, section)
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return refuse(http.StatusNotFound, NoSuchDirectorySentence)
		}
		imported, err := importedSkills(ctx, tx)
		if err != nil {
			return err
		}
		for _, stored := range paths {
			if reason := ReadOnlyReason(stored, section, imported); reason != "" {
				return refuse(http.StatusForbidden, fmt.Sprintf("%s cannot be deleted: %s", stored, reason))
			}
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM config_file WHERE section = ?1 AND substr(path, 1, length(?2)) = ?2",
			section, prefix); err != nil {
			return fmt.Errorf("delete config directory %s: %w", directory, err)
		}
		return nil
	})
}
