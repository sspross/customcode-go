package configpayload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	HashMemberName = configpath.ReservedRootName

	fieldSeparator  = "\x00"
	directoryMarker = "d"
	fileMarker      = "f"
)

type Entry struct {
	Path      string
	SizeBytes int
	Section   string
}

type member struct {
	name        string
	isDirectory bool
	content     string
	section     string
}

type Payload struct {
	members []member
}

func Load(ctx context.Context, config *configstore.Store, owner harness.Harness) (Payload, error) {
	files, err := config.Files(ctx)
	if err != nil {
		return Payload{}, err
	}
	return Resolve(files, owner), nil
}

func StoredEntries(ctx context.Context, config *configstore.Store) ([]Entry, error) {
	files, err := config.Files(ctx)
	if err != nil {
		return nil, err
	}
	return Stored(files), nil
}

func Stored(files []configstore.File) []Entry {
	entries := make([]Entry, 0, len(files))
	for _, file := range files {
		entries = append(entries, Entry{Path: file.Path, SizeBytes: len(file.Content), Section: file.Section})
	}
	return entries
}

func enclosingSkillPrefix(path string) (string, bool) {
	name, inSkill := configpath.SkillDirectoryName(path)
	if !inSkill {
		return "", false
	}
	return configpath.SkillsPrefix + "/" + name + "/", true
}

func Resolve(files []configstore.File, owner harness.Harness) Payload {
	members := map[string]member{}
	overriddenSkills := map[string]bool{}
	for _, file := range files {
		if file.Section != owner.Key {
			continue
		}
		members[file.Path] = member{name: file.Path, content: file.Content, section: file.Section}
		if prefix, inSkill := enclosingSkillPrefix(file.Path); inSkill {
			overriddenSkills[prefix] = true
		}
	}
	for _, file := range files {
		if file.Section != harness.SharedSection {
			continue
		}
		if _, overridden := members[file.Path]; overridden {
			continue
		}
		if prefix, inSkill := enclosingSkillPrefix(file.Path); inSkill && overriddenSkills[prefix] {
			continue
		}
		members[file.Path] = member{name: file.Path, content: file.Content, section: file.Section}
	}
	for _, file := range sortedByName(members) {
		ancestors := strings.Split(file.name, "/")
		for depth := 1; depth < len(ancestors); depth++ {
			directory := strings.Join(ancestors[:depth], "/")
			if _, present := members[directory]; !present {
				members[directory] = member{name: directory, isDirectory: true}
			}
		}
	}
	return Payload{members: sortedByName(members)}
}

func sortedByName(members map[string]member) []member {
	sorted := make([]member, 0, len(members))
	for _, each := range members {
		sorted = append(sorted, each)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })
	return sorted
}

func (p Payload) Hash() string {
	digest := sha256.New()
	for _, each := range p.members {
		_, _ = io.WriteString(digest, each.name+fieldSeparator)
		if each.isDirectory {
			_, _ = io.WriteString(digest, directoryMarker+fieldSeparator)
			continue
		}
		_, _ = io.WriteString(digest, fileMarker+fieldSeparator+strconv.Itoa(len(each.content))+fieldSeparator)
		_, _ = io.WriteString(digest, each.content)
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func (p Payload) Entries() []Entry {
	entries := []Entry{}
	for _, each := range p.members {
		if each.isDirectory {
			continue
		}
		entries = append(entries, Entry{Path: each.name, SizeBytes: len(each.content), Section: each.section})
	}
	return entries
}

func (p Payload) File(path string) (configstore.File, bool) {
	at := sort.Search(len(p.members), func(i int) bool { return p.members[i].name >= path })
	if at == len(p.members) || p.members[at].name != path || p.members[at].isDirectory {
		return configstore.File{}, false
	}
	found := p.members[at]
	return configstore.File{Section: found.section, Path: found.name, Content: found.content}, true
}
