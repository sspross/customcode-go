package skillimport

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/configpath"
)

var resolvedCommitPattern = regexp.MustCompile(`\A[0-9a-f]{7,40}\z`)

type Archive struct {
	OwnerRepo   string
	Ref         string
	ResolvedSHA string
	Files       map[string]string
}

func resolvedSHA(rootDirectory, ownerRepo string) string {
	owner, repo, _ := strings.Cut(ownerRepo, "/")
	candidate, named := strings.CutPrefix(rootDirectory, owner+"-"+repo+"-")
	if !named {
		candidate = rootDirectory[strings.LastIndex(rootDirectory, "-")+1:]
	}
	if !resolvedCommitPattern.MatchString(candidate) {
		return ""
	}
	return candidate
}

func unreadable(ownerRepo string, err error) error {
	return refuse(http.StatusBadGateway, "GitHub did not send a readable archive for '%s': %v", ownerRepo, err)
}

func isArchiveBookkeeping(header *tar.Header) bool {
	return header.Typeflag == tar.TypeXGlobalHeader
}

func extract(ownerRepo, ref string, archive []byte, maxExtractedBytes int64) (Archive, error) {
	extracted := Archive{OwnerRepo: ownerRepo, Ref: ref, Files: map[string]string{}}
	decompressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return Archive{}, unreadable(ownerRepo, err)
	}
	members := tar.NewReader(decompressed)
	rootDirectory := ""
	var totalBytes int64
	for {
		header, err := members.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Archive{}, unreadable(ownerRepo, err)
		}
		if isArchiveBookkeeping(header) {
			continue
		}
		firstSegment, _, _ := strings.Cut(header.Name, "/")
		if rootDirectory == "" {
			rootDirectory = firstSegment
		}
		if header.Typeflag != tar.TypeReg || firstSegment != rootDirectory {
			continue
		}
		relative := strings.TrimLeft(header.Name[len(rootDirectory):], "/")
		if relative == "" || configpath.PathError(relative) != "" || configpath.HasExcludedSegment(relative) {
			continue
		}
		totalBytes += header.Size
		if totalBytes > maxExtractedBytes {
			return Archive{}, refuse(http.StatusBadGateway, "'%s' expands to more than this importer will read.", ownerRepo)
		}
		content, err := io.ReadAll(members)
		if err != nil {
			return Archive{}, unreadable(ownerRepo, err)
		}
		if !utf8.Valid(content) {
			continue
		}
		extracted.Files[relative] = string(content)
	}
	extracted.ResolvedSHA = resolvedSHA(rootDirectory, ownerRepo)
	return extracted, nil
}
