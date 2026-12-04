package harness

const SharedSection = "shared"

type DeployOwnedUnit struct {
	Section     string
	Path        string
	IsDirectory bool
}

func unionInHarnessOrder(valuesOf func(Harness) []string) []string {
	var union []string
	seen := map[string]bool{}
	for _, each := range All() {
		for _, value := range valuesOf(each) {
			if !seen[value] {
				seen[value] = true
				union = append(union, value)
			}
		}
	}
	return union
}

func Sections() []string {
	sections := []string{SharedSection}
	for _, each := range All() {
		sections = append(sections, each.Key)
	}
	return sections
}

func SpawnEnvVars() []string {
	return unionInHarnessOrder(func(h Harness) []string {
		if h.SpawnEnvVar == "" {
			return nil
		}
		return []string{h.SpawnEnvVar}
	})
}

func MachineLocalFilenames() []string {
	return unionInHarnessOrder(Harness.MachineLocalFilenames)
}

func MachineLocalRootFilenames() []string {
	return unionInHarnessOrder(func(h Harness) []string { return h.MachineLocalRootFilenames })
}

func MachineLocalDirPrefixes() []string {
	return unionInHarnessOrder(func(h Harness) []string { return h.MachineLocalDirPrefixes })
}

func MachineLocalSuffixes() []string {
	return unionInHarnessOrder(func(h Harness) []string { return h.MachineLocalSuffixes })
}

func RuntimeOwnedSkillDirs() []string {
	return unionInHarnessOrder(func(h Harness) []string { return h.RuntimeOwnedSkillDirs })
}

func DeployOwnedUnits() []DeployOwnedUnit {
	var units []DeployOwnedUnit
	for _, prefix := range unionInHarnessOrder(func(h Harness) []string { return h.DeployOwnedDirPrefixes }) {
		units = append(units, DeployOwnedUnit{Section: SharedSection, Path: prefix, IsDirectory: true})
	}
	for _, each := range All() {
		for _, path := range each.DeployOwnedFiles() {
			units = append(units, DeployOwnedUnit{Section: each.Key, Path: path})
		}
	}
	return units
}
