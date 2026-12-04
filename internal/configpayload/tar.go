package configpayload

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"time"
)

const (
	fileMode      = 0o644
	directoryMode = 0o755
)

func header(name string, typeflag byte, mode int64, sizeBytes int) *tar.Header {
	return &tar.Header{
		Name:     name,
		Typeflag: typeflag,
		Mode:     mode,
		Size:     int64(sizeBytes),
		ModTime:  time.Unix(0, 0),
	}
}

func addFile(archive *tar.Writer, name, content string) error {
	if err := archive.WriteHeader(header(name, tar.TypeReg, fileMode, len(content))); err != nil {
		return fmt.Errorf("write config tar member %s: %w", name, err)
	}
	if _, err := io.WriteString(archive, content); err != nil {
		return fmt.Errorf("write config tar member %s: %w", name, err)
	}
	return nil
}

func (p Payload) Tar() ([]byte, error) {
	var packed bytes.Buffer
	compressed := gzip.NewWriter(&packed)
	archive := tar.NewWriter(compressed)
	if err := addFile(archive, HashMemberName, p.Hash()); err != nil {
		return nil, err
	}
	for _, each := range p.members {
		if each.isDirectory {
			if err := archive.WriteHeader(header(each.name, tar.TypeDir, directoryMode, 0)); err != nil {
				return nil, fmt.Errorf("write config tar member %s: %w", each.name, err)
			}
			continue
		}
		if err := addFile(archive, each.name, each.content); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, fmt.Errorf("close config tar: %w", err)
	}
	if err := compressed.Close(); err != nil {
		return nil, fmt.Errorf("close config tar: %w", err)
	}
	return packed.Bytes(), nil
}
