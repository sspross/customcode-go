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

const wholeSkillOnlyReason = "%[1]s is part of %[2]s, and a skill is overridden whole, never file by " +
	"file: a Harness's skill directory replaces the shared skill of that name entirely, so copying " +
	"this one file would leave the Harness holding a skill with the rest of its files missing. " +
	"Override %[2]s instead."

type Overridden struct {
	Section string
	Path    string
}

func ownSkillPrefix(directory string) (string, bool) {
	segments := strings.Split(directory, "/")
	if len(segments) != 2 || segments[0] != configpath.SkillsPrefix {
		return "", false
	}
	return directory + "/", true
}

func sharedUnitPaths(ctx context.Context, db queryer, path string, unit OverrideUnit) ([]string, error) {
	if unit == UnitFile {
		exists, err := rowExists(ctx, db, path, harness.SharedSection)
		if err != nil || !exists {
			return nil, err
		}
		return []string{path}, nil
	}
	prefix, isSkillDirectory := ownSkillPrefix(path)
	if !isSkillDirectory {
		return nil, nil
	}
	return pathsUnder(ctx, db, prefix, harness.SharedSection)
}

func sharedContent(ctx context.Context, db queryer, path string) (string, error) {
	var content string
	err := db.QueryRowContext(ctx,
		"SELECT content FROM config_file WHERE section = ? AND path = ?", harness.SharedSection, path).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", refuse(http.StatusNotFound, NoSuchFileSentence)
	}
	if err != nil {
		return "", fmt.Errorf("read shared config file %s: %w", path, err)
	}
	return content, nil
}

func (s *Store) copySharedUnit(ctx context.Context, db queryer, path string, unit OverrideUnit, section string) (string, error) {
	if unit != UnitFile && unit != UnitSkill {
		return "", refuse(http.StatusUnprocessableEntity,
			fmt.Sprintf("'%s' is not a unit an override can copy; it is %s or %s.", unit, UnitFile, UnitSkill))
	}
	reason, err := readOnlyReasonIn(ctx, db, path, section)
	if err != nil {
		return "", err
	}
	if reason != "" {
		return "", refuse(http.StatusForbidden, reason)
	}
	if name, inSkill := configpath.SkillDirectoryName(path); unit == UnitFile && inSkill {
		return "", refuse(http.StatusUnprocessableEntity,
			fmt.Sprintf(wholeSkillOnlyReason, path, skillsTreePrefix+name))
	}
	sources, err := sharedUnitPaths(ctx, db, path, unit)
	if err != nil {
		return "", err
	}
	if len(sources) == 0 {
		if unit == UnitFile {
			return "", refuse(http.StatusNotFound, NoSuchFileSentence)
		}
		return "", refuse(http.StatusNotFound, NoSuchDirectorySentence)
	}
	for _, source := range sources {
		content, err := sharedContent(ctx, db, source)
		if err != nil {
			return "", err
		}
		if err := s.createRow(ctx, db, source, content, section); err != nil {
			return "", err
		}
	}
	skillEntry := path + "/" + configpath.SkillFilename
	if unit == UnitSkill && slices.Contains(sources, skillEntry) {
		return skillEntry, nil
	}
	return sources[0], nil
}

func (s *Store) Override(ctx context.Context, path string, unit OverrideUnit, section string) (Overridden, error) {
	var landing string
	err := s.write(ctx, func(tx *sql.Tx) error {
		copied, err := s.copySharedUnit(ctx, tx, path, unit, section)
		landing = copied
		return err
	})
	if err != nil {
		return Overridden{}, err
	}
	return Overridden{Section: section, Path: landing}, nil
}
