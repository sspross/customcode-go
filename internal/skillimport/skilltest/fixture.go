package skilltest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const (
	OwnerRepo = "octo/skills"
	SHA       = "9f1c2ab"
	Root      = "octo-skills-" + SHA

	repoDirectory  = "skill_repo"
	fileMode       = 0o644
	directoryMode  = 0o755
	globalHeader   = "pax_global_header"
	commentRecord  = "comment"
	directoryEnder = "/"
)

//go:embed all:skill_repo
var repo embed.FS

func RepoFiles() map[string]string {
	files := map[string]string{}
	err := fs.WalkDir(repo, repoDirectory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := repo.ReadFile(path)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(path, repoDirectory+"/")] = string(content)
		return nil
	})
	if err != nil {
		panic(err)
	}
	return files
}

func RepoFilesWith(changes map[string]string) map[string]string {
	files := RepoFiles()
	maps.Copy(files, changes)
	return files
}

func RepoFilesWithout(prefixes ...string) map[string]string {
	files := RepoFiles()
	maps.DeleteFunc(files, func(path, _ string) bool {
		return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(path, prefix) })
	})
	return files
}

type Member struct {
	Name     string
	Content  string
	Typeflag byte
	Linkname string
}

func FileMembers(root string, files map[string]string) []Member {
	members := []Member{
		{Name: globalHeader, Typeflag: tar.TypeXGlobalHeader},
		{Name: root + directoryEnder, Typeflag: tar.TypeDir},
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		members = append(members, Member{Name: root + "/" + path, Content: files[path], Typeflag: tar.TypeReg})
	}
	return members
}

func TarballOf(members []Member) []byte {
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	writer := tar.NewWriter(compressed)
	for _, member := range members {
		header := &tar.Header{Name: member.Name, Typeflag: member.Typeflag, Linkname: member.Linkname, Mode: fileMode}
		switch member.Typeflag {
		case tar.TypeXGlobalHeader:
			header = &tar.Header{Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{commentRecord: SHA}}
		case tar.TypeDir:
			header.Mode = directoryMode
		case tar.TypeReg:
			header.Size = int64(len(member.Content))
		}
		if err := writer.WriteHeader(header); err != nil {
			panic(err)
		}
		if member.Typeflag == tar.TypeReg {
			if _, err := writer.Write([]byte(member.Content)); err != nil {
				panic(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}
	if err := compressed.Close(); err != nil {
		panic(err)
	}
	return archive.Bytes()
}

func Tarball(files map[string]string) []byte {
	return TarballOf(FileMembers(Root, files))
}
