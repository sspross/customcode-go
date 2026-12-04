package skillimport

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/configstore"
)

const neverCarriedProblem = "the payload never carries a file of that name"

type UpdatePlan struct {
	Mirror         configstore.SkillMirror
	SkillsAdded    []string
	SkillsUnticked []string
	SkillsRemoved  []string
}

func distinctSorted(names []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

func (a Archive) offeredByName() map[string][]OfferedSkill {
	byName := map[string][]OfferedSkill{}
	for _, skill := range a.OfferedSkills() {
		byName[skill.Name] = append(byName[skill.Name], skill)
	}
	return byName
}

func placesOf(matches []OfferedSkill) string {
	places := []string{}
	for _, match := range matches {
		places = append(places, match.Path)
	}
	return strings.Join(places, ", ")
}

func (a Archive) notOffered(name string) error {
	return refuse(http.StatusUnprocessableEntity, "%s does not offer a skill named '%s'.", a.OwnerRepo, name)
}

func unusableName(name string) error {
	problem := configpath.SkillNameError(name)
	if problem == "" {
		return nil
	}
	return refuse(http.StatusUnprocessableEntity, "'%s' cannot be imported as a skill: %s.", name, problem)
}

func storableFilesError(files map[string]string) error {
	for _, path := range slices.Sorted(maps.Keys(files)) {
		problem := configpath.PathError(path)
		if problem == "" && configpath.IsExcluded(path) {
			problem = neverCarriedProblem
		}
		if problem != "" {
			return refuse(http.StatusUnprocessableEntity, "'%s' cannot be stored: %s.", path, problem)
		}
	}
	return nil
}

func (a Archive) landInto(destination map[string]string, skill OfferedSkill) {
	for below, text := range a.filesOf(skill) {
		destination[configstore.SkillDirectory(skill.Name)+"/"+below] = text
	}
}

func (a Archive) PlanImport(skillNames []string) (configstore.SkillImport, error) {
	wanted := distinctSorted(skillNames)
	if len(wanted) == 0 {
		return configstore.SkillImport{}, refuse(http.StatusUnprocessableEntity, "Tick at least one skill to import.")
	}
	byName := a.offeredByName()
	files := map[string]string{}
	for _, name := range wanted {
		matches := byName[name]
		if len(matches) == 0 {
			return configstore.SkillImport{}, a.notOffered(name)
		}
		if err := unusableName(name); err != nil {
			return configstore.SkillImport{}, err
		}
		if len(matches) > 1 {
			return configstore.SkillImport{}, refuse(http.StatusConflict,
				"%s holds more than one skill named '%s' (%s). They would flatten onto the same directory.",
				a.OwnerRepo, name, placesOf(matches))
		}
		a.landInto(files, matches[0])
	}
	if err := storableFilesError(files); err != nil {
		return configstore.SkillImport{}, err
	}
	return configstore.SkillImport{
		OwnerRepo:        a.OwnerRepo,
		TrackedRef:       a.Ref,
		ImportedSHA:      a.ResolvedSHA,
		PickedSkillNames: wanted,
		Files:            files,
	}, nil
}

func (a Archive) PlanUpdate(recordedSkillNames, skillNames []string) (UpdatePlan, error) {
	wanted := distinctSorted(skillNames)
	if len(wanted) == 0 {
		return UpdatePlan{}, refuse(http.StatusUnprocessableEntity,
			"Tick at least one skill to keep. Removing the source is the other action.")
	}
	plan := UpdatePlan{
		Mirror:         configstore.SkillMirror{Files: map[string]string{}, ImportedSHA: a.ResolvedSHA},
		SkillsAdded:    []string{},
		SkillsUnticked: []string{},
		SkillsRemoved:  []string{},
	}
	for _, name := range distinctSorted(recordedSkillNames) {
		if !slices.Contains(wanted, name) {
			plan.SkillsUnticked = append(plan.SkillsUnticked, name)
		}
	}
	byName := a.offeredByName()
	for _, name := range wanted {
		isNewlyTicked := !slices.Contains(recordedSkillNames, name)
		if isNewlyTicked {
			plan.SkillsAdded = append(plan.SkillsAdded, name)
		}
		matches := byName[name]
		if len(matches) == 0 {
			if isNewlyTicked {
				return UpdatePlan{}, a.notOffered(name)
			}
			plan.SkillsRemoved = append(plan.SkillsRemoved, name)
			continue
		}
		if isNewlyTicked {
			if err := unusableName(name); err != nil {
				return UpdatePlan{}, err
			}
		}
		if len(matches) > 1 {
			return UpdatePlan{}, refuse(http.StatusConflict,
				"%s now holds more than one skill named '%s' (%s). They would flatten onto the same directory.",
				a.OwnerRepo, name, placesOf(matches))
		}
		plan.Mirror.MirroredDirectories = append(plan.Mirror.MirroredDirectories, configstore.SkillDirectory(name))
		plan.Mirror.PickedSkillNames = append(plan.Mirror.PickedSkillNames, name)
		a.landInto(plan.Mirror.Files, matches[0])
	}
	if err := storableFilesError(plan.Mirror.Files); err != nil {
		return UpdatePlan{}, err
	}
	plan.Mirror.EmptiedSkillNames = slices.Concat(plan.SkillsRemoved, plan.SkillsUnticked)
	return plan, nil
}
