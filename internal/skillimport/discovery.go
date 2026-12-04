package skillimport

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
)

const (
	maxSkillDepthSegments = 3
	repoRootDepthSegments = 1
)

var agentProjectSkillDirectories = []string{
	".agents/skills",
	".claude/skills",
	".cline/skills",
	".codebuddy/skills",
	".codex/skills",
	".commandcode/skills",
	".continue/skills",
	".github/skills",
	".goose/skills",
	".grok/skills",
	".iflow/skills",
	".junie/skills",
	".kilocode/skills",
	".kimchi/skills",
	".kiro/skills",
	".minimax/skills",
	".mux/skills",
	".neovate/skills",
	".opencode/skills",
	".openhands/skills",
	".pi/skills",
	".qoder/skills",
	".roo/skills",
	".trae/skills",
	".windsurf/skills",
	".zcode/skills",
	".zencoder/skills",
}

var catalogRoots = []string{"", "skills", "skills/.curated", "skills/.experimental", "skills/.system"}

var skippedDirectoryNames = []string{"node_modules", ".git", "dist", "build", "__pycache__"}

type OfferedSkill struct {
	Name        string
	Path        string
	Description string
}

func discoveryRoots() []string {
	return slices.Concat(catalogRoots, agentProjectSkillDirectories)
}

func skillFilePath(directory string) string {
	if directory == "" {
		return configpath.SkillFilename
	}
	return directory + "/" + configpath.SkillFilename
}

func skillDirectoryOf(path string) (string, bool) {
	if path == configpath.SkillFilename {
		return "", true
	}
	return strings.CutSuffix(path, "/"+configpath.SkillFilename)
}

func belowRoot(directory, root string) (string, bool) {
	if root == "" || directory == root {
		return strings.TrimPrefix(directory, root), true
	}
	return strings.CutPrefix(directory, root+"/")
}

func segmentsOf(relative string) []string {
	if relative == "" {
		return nil
	}
	return strings.Split(relative, "/")
}

func isShadowedBelow(relative, root string, holders map[string]bool) bool {
	segments := segmentsOf(relative)
	for count := 1; count < len(segments); count++ {
		ancestor := strings.Join(segments[:count], "/")
		if root != "" {
			ancestor = root + "/" + ancestor
		}
		if holders[ancestor] {
			return true
		}
	}
	return false
}

func hasSkippedSegment(directory string) bool {
	for segment := range strings.SplitSeq(directory, "/") {
		if slices.Contains(skippedDirectoryNames, segment) {
			return true
		}
	}
	return false
}

func (a Archive) discoveredSkillDirectories() []string {
	holders := map[string]bool{}
	for path := range a.Files {
		if directory, holds := skillDirectoryOf(path); holds {
			holders[directory] = true
		}
	}
	found := map[string]bool{}
	for _, root := range discoveryRoots() {
		bound := maxSkillDepthSegments
		if root == "" {
			bound = repoRootDepthSegments
		}
		for directory := range holders {
			relative, isBelow := belowRoot(directory, root)
			if !isBelow || len(segmentsOf(relative)) > bound {
				continue
			}
			if hasSkippedSegment(directory) || isShadowedBelow(relative, root, holders) {
				continue
			}
			found[directory] = true
		}
	}
	for _, directory := range pluginManifestSkillDirectories(a.Files) {
		if holders[directory] {
			found[directory] = true
		}
	}
	directories := make([]string, 0, len(found))
	for directory := range found {
		directories = append(directories, directory)
	}
	return directories
}

func (a Archive) offeredName(directory, skillFile string) string {
	if directory != "" {
		return directory[strings.LastIndex(directory, "/")+1:]
	}
	if name := frontmatterValue(skillFile, nameKey); name != "" {
		return name
	}
	_, repo, _ := strings.Cut(a.OwnerRepo, "/")
	return repo
}

func (a Archive) OfferedSkills() []OfferedSkill {
	offered := []OfferedSkill{}
	for _, directory := range a.discoveredSkillDirectories() {
		skillFile := a.Files[skillFilePath(directory)]
		if isInternal(skillFile) {
			continue
		}
		offered = append(offered, OfferedSkill{
			Name:        a.offeredName(directory, skillFile),
			Path:        directory,
			Description: description(skillFile),
		})
	}
	slices.SortFunc(offered, func(left, right OfferedSkill) int {
		return cmp.Or(cmp.Compare(left.Name, right.Name), cmp.Compare(left.Path, right.Path))
	})
	return offered
}

func (a Archive) filesOf(skill OfferedSkill) map[string]string {
	prefix := ""
	if skill.Path != "" {
		prefix = skill.Path + "/"
	}
	files := map[string]string{}
	for path, text := range a.Files {
		if below, isBelow := strings.CutPrefix(path, prefix); isBelow {
			files[below] = text
		}
	}
	return files
}
