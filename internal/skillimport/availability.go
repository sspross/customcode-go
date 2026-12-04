package skillimport

import (
	"fmt"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/configstore"
)

const (
	HeldBySource      = "source"
	HeldByHandWritten = "hand-written"
)

type SkillHolder struct {
	Kind      string
	OwnerRepo string
}

type Availability struct {
	Directory  string
	Holder     *SkillHolder
	NameUsable bool
	Reason     string
}

func unavailableReason(name, directory string, holder *SkillHolder, nameError string) string {
	switch {
	case nameError != "":
		return fmt.Sprintf("'%s' cannot be a skill here: %s.", name, nameError)
	case holder == nil:
		return ""
	case holder.Kind == HeldBySource:
		return fmt.Sprintf("%s is already held by the skills imported from %s. Remove that source, "+
			"or the skill from it, to make room.", directory, holder.OwnerRepo)
	}
	return directory + " is already a skill you wrote. Delete or rename it to make room for upstream's."
}

func Availabilities(names []string, rows []configstore.SkillRow, askingSourceID int64) map[string]Availability {
	held := map[string]*SkillHolder{}
	for _, row := range rows {
		name, inSkill := configpath.SkillDirectoryName(row.Path)
		if !inSkill || (row.IsImported() && row.SourceID == askingSourceID) {
			continue
		}
		directory := configstore.SkillDirectory(name)
		if _, known := held[directory]; known {
			continue
		}
		holder := &SkillHolder{Kind: HeldByHandWritten}
		if row.IsImported() {
			holder = &SkillHolder{Kind: HeldBySource, OwnerRepo: row.OwnerRepo}
		}
		held[directory] = holder
	}
	availabilities := map[string]Availability{}
	for _, name := range names {
		directory := configstore.SkillDirectory(name)
		nameError := configpath.SkillNameError(name)
		availabilities[name] = Availability{
			Directory:  directory,
			Holder:     held[directory],
			NameUsable: nameError == "",
			Reason:     unavailableReason(name, directory, held[directory], nameError),
		}
	}
	return availabilities
}
