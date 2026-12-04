package configstore

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	skillsTreePrefix = configpath.SkillsPrefix + "/"

	notebookSkillPrefix = skillsTreePrefix + "customcode-notebook/"
	parcelSkillPrefix   = skillsTreePrefix + "customcode-parcel/"

	notebookSkillReason = "The customcode-notebook skill is customcode's own code. It ships with the " +
		"server and is rewritten when the server starts, so an edit here would be overwritten on the " +
		"next start."
	parcelSkillReason = "The customcode-parcel skill is customcode's own code. It teaches the Agent " +
		"the parcel wire contract, ships with the server and is rewritten when the server starts, so " +
		"an edit here would be overwritten on the next start."
	claudeInstructionsReason = "CUSTOMCODE.md is what customcode itself tells the Agent about this " +
		"environment. It ships with the server and is rewritten when the server starts, so an edit " +
		"here would be overwritten on the next start. The file that reaches it is yours: drop the " +
		"@CUSTOMCODE.md line from CLAUDE.md to switch these instructions off."
	piInstructionsReason = "APPEND_SYSTEM.md is what customcode itself tells a Pi agent about this " +
		"environment. It ships with the server and is rewritten when the server starts, so an edit " +
		"here would be overwritten on the next start. Pi has no import line to drop, so unlike " +
		"Claude Code's CUSTOMCODE.md these instructions cannot be switched off; AGENTS.md beside it " +
		"is wholly yours."
	opencodeInstructionsReason = "CUSTOMCODE.md is what customcode itself tells an opencode agent " +
		"about this environment. It ships with the server and is rewritten when the server starts, " +
		"so an edit here would be overwritten on the next start. The pointer to it is yours: delete " +
		"the instructions entry in opencode.json to switch these instructions off."
	codexInstructionsReason = "CUSTOMCODE.md is what customcode itself tells a Codex agent about " +
		"this environment. It ships with the server and is rewritten when the server starts, so an " +
		"edit here would be overwritten on the next start. The pointer to it is yours: drop the line " +
		"naming it from AGENTS.md to switch these instructions off. Codex has no import syntax, so " +
		"that line asks the agent to read this file rather than pulling it in."
	antigravityInstructionsReason = "rules/customcode.md is what customcode itself tells an " +
		"Antigravity agent about this environment. It ships with the server and is rewritten when " +
		"the server starts, so an edit here would be overwritten on the next start. Antigravity " +
		"loads every always-on rule in this folder by itself, so there is no pointer to drop and " +
		"these instructions cannot be switched off; AGENTS.md is wholly yours."

	shadowDeployOwnedFileReason = "%s is customcode's own file, deploy-owned in %s. No other section " +
		"may hold that path: it would override customcode's copy for one Harness, and no release " +
		"could correct what it says."
	shadowDeployOwnedSkillReason = "%s is customcode's own code, deploy-owned in %s. No other section " +
		"may hold a copy of it: the copy would replace what customcode says about itself for one " +
		"Harness, and no release could correct it."
	importedSkillReason = "%s was imported from %s. An imported skill belongs to its source and is " +
		"mirrored from upstream on every Update, so it is read-only here. To change one, fork it " +
		"upstream and import your fork."
	shadowImportedSkillReason = "%s was imported from %s into the %s section. No other section may " +
		"hold a file under it: it would override the imported skill for one Harness, and an imported " +
		"skill is read-only with no escape hatch. To change one, fork it upstream and import your fork."
)

type ImportedSkill struct {
	OwnerRepo string
	Section   string
}

type ImportedSkills map[string]ImportedSkill

type ownership struct {
	ownReasons   map[string]string
	shadowReason string
}

func deployOwnedSkillReasons() map[string]string {
	return map[string]string{
		notebookSkillPrefix: notebookSkillReason,
		parcelSkillPrefix:   parcelSkillReason,
	}
}

func instructionsReasons() map[string]string {
	return map[string]string{
		harness.ClaudeCode.Key:  claudeInstructionsReason,
		harness.Pi.Key:          piInstructionsReason,
		harness.Opencode.Key:    opencodeInstructionsReason,
		harness.Codex.Key:       codexInstructionsReason,
		harness.Antigravity.Key: antigravityInstructionsReason,
	}
}

func deployOwnedSkillPrefix(path string) (string, bool) {
	for prefix := range deployOwnedSkillReasons() {
		if strings.HasPrefix(path, prefix) {
			return prefix, true
		}
	}
	return "", false
}

func deployOwnedFileSections(path string) []string {
	var sections []string
	for _, each := range harness.All() {
		if slices.Contains(each.DeployOwnedFiles(), path) {
			sections = append(sections, each.Key)
		}
	}
	return sections
}

func IsDeployOwned(path string) bool {
	if len(deployOwnedFileSections(path)) > 0 {
		return true
	}
	_, inSkill := deployOwnedSkillPrefix(path)
	return inSkill
}

func deployOwnership(path string) (ownership, bool) {
	if sections := deployOwnedFileSections(path); len(sections) > 0 {
		reasons := map[string]string{}
		for _, section := range sections {
			reasons[section] = instructionsReasons()[section]
		}
		return ownership{
			ownReasons:   reasons,
			shadowReason: fmt.Sprintf(shadowDeployOwnedFileReason, path, sectionsPhrase(sections)),
		}, true
	}
	if prefix, found := deployOwnedSkillPrefix(path); found {
		owners := []string{harness.SharedSection}
		return ownership{
			ownReasons:   map[string]string{harness.SharedSection: deployOwnedSkillReasons()[prefix]},
			shadowReason: fmt.Sprintf(shadowDeployOwnedFileReason, path, sectionsPhrase(owners)),
		}, true
	}
	return ownership{}, false
}

func skillDirectory(path string) (string, bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) < 2 || segments[0] != configpath.SkillsPrefix {
		return "", false
	}
	return skillsTreePrefix + segments[1], true
}

func skillDirectoryOfFile(path string) (string, bool) {
	name, found := configpath.SkillDirectoryName(path)
	if !found {
		return "", false
	}
	return skillsTreePrefix + name, true
}

func importedSkillOwnership(path string, imported ImportedSkills) (ownership, bool) {
	directory, found := skillDirectory(path)
	if !found {
		return ownership{}, false
	}
	owner, found := imported[directory]
	if !found {
		return ownership{}, false
	}
	return ownership{
		ownReasons: map[string]string{
			owner.Section: fmt.Sprintf(importedSkillReason, directory, owner.OwnerRepo),
		},
		shadowReason: fmt.Sprintf(shadowImportedSkillReason, directory, owner.OwnerRepo, SectionLabel(owner.Section)),
	}, true
}

func ownershipOf(path string, imported ImportedSkills) (ownership, bool) {
	if owned, found := deployOwnership(path); found {
		return owned, true
	}
	return importedSkillOwnership(path, imported)
}

func skillOwnership(directory string, imported ImportedSkills) (ownership, bool) {
	if owned, found := importedSkillOwnership(directory, imported); found {
		return owned, true
	}
	reason, found := deployOwnedSkillReasons()[directory+"/"]
	if !found {
		return ownership{}, false
	}
	owners := []string{harness.SharedSection}
	return ownership{
		ownReasons:   map[string]string{harness.SharedSection: reason},
		shadowReason: fmt.Sprintf(shadowDeployOwnedSkillReason, directory, sectionsPhrase(owners)),
	}, true
}

func ReadOnlyReason(path, section string, imported ImportedSkills) string {
	owned, found := ownershipOf(path, imported)
	if !found {
		return ""
	}
	if reason, owns := owned.ownReasons[section]; owns {
		return reason
	}
	return owned.shadowReason
}

func (s *Store) ImportedSkills(ctx context.Context) (ImportedSkills, error) {
	return importedSkills(ctx, s.db)
}

func (s *Store) ReadOnlyReason(ctx context.Context, path, section string) (string, error) {
	imported, err := importedSkills(ctx, s.db)
	if err != nil {
		return "", err
	}
	return ReadOnlyReason(path, section, imported), nil
}

func importedSkills(ctx context.Context, db queryer) (ImportedSkills, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT config_file.path, config_file.section, skill_source.owner_repo
		 FROM config_file JOIN skill_source ON skill_source.id = config_file.source_id
		 WHERE substr(config_file.path, 1, length(?1)) = ?1
		 ORDER BY config_file.path, config_file.section`, skillsTreePrefix)
	if err != nil {
		return nil, fmt.Errorf("list imported skills: %w", err)
	}
	defer func() { _ = rows.Close() }()
	imported := ImportedSkills{}
	for rows.Next() {
		var path string
		var skill ImportedSkill
		if err := rows.Scan(&path, &skill.Section, &skill.OwnerRepo); err != nil {
			return nil, fmt.Errorf("list imported skills: %w", err)
		}
		directory, found := skillDirectoryOfFile(path)
		if !found {
			continue
		}
		if _, known := imported[directory]; !known {
			imported[directory] = skill
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list imported skills: %w", err)
	}
	return imported, nil
}
