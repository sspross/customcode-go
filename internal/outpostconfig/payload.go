package outpostconfig

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
)

const maxPayloadMB = 256

var (
	errNoHashMember     = errors.New("the tar holds no hash member")
	errSecondHashMember = errors.New("the tar holds a second hash member")
	errHashMemberNoHash = errors.New("the tar's hash member is not a content hash")
	errMemberNotPlain   = errors.New("the tar holds a member that is neither a file nor a directory")
	errMemberRefused    = errors.New("the tar holds a member outside the Config Dir")
	errPayloadTooLarge  = fmt.Errorf("the tar unpacks to more than %d MB", maxPayloadMB)

	contentHashPattern = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
)

type carriedFile struct {
	path    string
	content []byte
}

type payload struct {
	hash  string
	files []carriedFile
}

func readPayload(packed io.Reader) (payload, error) {
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		return payload{}, fmt.Errorf("read the tar: %w", err)
	}
	defer func() { _ = unpacked.Close() }()
	var read payload
	hasHash := false
	remainingBytes := int64(maxPayloadMB) << 20
	archive := tar.NewReader(unpacked)
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return payload{}, fmt.Errorf("read the tar: %w", err)
		}
		if header.Typeflag == tar.TypeDir {
			if reason := configpath.PathError(strings.TrimSuffix(header.Name, "/")); reason != "" {
				return payload{}, fmt.Errorf("%w: %q: %s", errMemberRefused, header.Name, reason)
			}
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return payload{}, fmt.Errorf("%w: %q", errMemberNotPlain, header.Name)
		}
		if header.Size > remainingBytes {
			return payload{}, errPayloadTooLarge
		}
		remainingBytes -= header.Size
		content, err := io.ReadAll(io.LimitReader(archive, header.Size))
		if err != nil {
			return payload{}, fmt.Errorf("read the tar: %w", err)
		}
		if header.Name == configpath.ReservedRootName {
			if hasHash {
				return payload{}, errSecondHashMember
			}
			hasHash = true
			read.hash = strings.TrimSpace(string(content))
			continue
		}
		if reason := configpath.PathError(header.Name); reason != "" {
			return payload{}, fmt.Errorf("%w: %q: %s", errMemberRefused, header.Name, reason)
		}
		read.files = append(read.files, carriedFile{path: header.Name, content: content})
	}
	if !hasHash {
		return payload{}, errNoHashMember
	}
	if !contentHashPattern.MatchString(read.hash) {
		return payload{}, errHashMemberNoHash
	}
	return read, nil
}
