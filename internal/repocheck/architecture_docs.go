package repocheck

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const corpusFileMaxBytes = 3_000_000

var (
	architecturePathRoots = []string{"", "web/src/spa", "web", "internal/agentconfig/tree"}
	topLevelDirectories   = []string{"api", "ast-grep", "cmd", "docs", "internal", "scripts", "web"}

	backticked     = regexp.MustCompile("`([^`\\n]+)`")
	fencedBlock    = regexp.MustCompile("(?ms)^```.*?^```")
	word           = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	identifier     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(\))?$`)
	fileName       = regexp.MustCompile(`\.[A-Za-z0-9]{1,5}$`)
	notARepoPath   = regexp.MustCompile(`[\s<>*{}$]|://|^[~/.]`)
	markdownSuffix = ".md"
)

type RepositoryNames struct {
	root      string
	fileNames map[string]bool
	words     map[string]bool
}

func ReadRepositoryNames(root string, paths []string) (*RepositoryNames, error) {
	names := &RepositoryNames{root: root, fileNames: map[string]bool{}, words: map[string]bool{}}
	for _, tracked := range paths {
		names.fileNames[path.Base(tracked)] = true
		if strings.HasSuffix(tracked, markdownSuffix) {
			continue
		}
		absolutePath := filepath.Join(root, filepath.FromSlash(tracked))
		info, err := os.Lstat(absolutePath)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > corpusFileMaxBytes {
			continue
		}
		content, err := os.ReadFile(absolutePath)
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(content) {
			continue
		}
		for _, found := range word.FindAll(content, -1) {
			names.words[string(found)] = true
		}
	}
	return names, nil
}

func (names *RepositoryNames) Unknown(markdown string) []string {
	var unknown []string
	for _, match := range backticked.FindAllStringSubmatch(fencedBlock.ReplaceAllString(markdown, ""), -1) {
		token := match[1]
		switch {
		case namesARepoPath(token):
			if !names.pathExists(token) {
				unknown = append(unknown, token)
			}
		case !strings.Contains(token, "/") && !strings.Contains(token, " ") && fileName.MatchString(token):
			if !names.fileNames[token] && !names.spellsEveryPart(token) {
				unknown = append(unknown, token)
			}
		case identifier.MatchString(token):
			if !names.fileNames[token] && !names.spellsEveryPart(token) {
				unknown = append(unknown, token)
			}
		}
	}
	slices.Sort(unknown)
	return slices.Compact(unknown)
}

func namesARepoPath(token string) bool {
	if !strings.Contains(token, "/") || notARepoPath.MatchString(token) {
		return false
	}
	firstSegment, _, _ := strings.Cut(token, "/")
	return slices.Contains(topLevelDirectories, firstSegment) || fileName.MatchString(token)
}

func (names *RepositoryNames) pathExists(token string) bool {
	for _, pathRoot := range architecturePathRoots {
		if _, err := os.Lstat(filepath.Join(names.root, filepath.FromSlash(pathRoot), filepath.FromSlash(token))); err == nil {
			return true
		}
	}
	return false
}

func (names *RepositoryNames) spellsEveryPart(token string) bool {
	for _, part := range strings.Split(strings.TrimSuffix(token, "()"), ".") {
		if !names.words[part] {
			return false
		}
	}
	return true
}
