package skillimport

import (
	"strings"

	"github.com/sspross/customcode-go/internal/configstore"
)

const (
	PickPresent = "present"
	PickMissing = "missing"
)

type PickState struct {
	Name      string
	Directory string
	State     string
}

func PickStates(source configstore.SkillSource, rows []configstore.SkillRow) []PickState {
	states := []PickState{}
	for _, name := range distinctSorted(source.PickedSkillNames) {
		directory := configstore.SkillDirectory(name)
		state := PickMissing
		for _, row := range rows {
			if row.SourceID == source.ID && strings.HasPrefix(row.Path, directory+"/") {
				state = PickPresent
				break
			}
		}
		states = append(states, PickState{Name: name, Directory: directory, State: state})
	}
	return states
}
