package repocheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var privateHostnamePatterns = []*regexp.Regexp{
	regexp.MustCompile(`tail[0-9a-f]+\.ts\.net`),
	regexp.MustCompile(`\.orb\.local`),
}

func TrackedFiles(ctx context.Context, root string) ([]string, error) {
	command := exec.CommandContext(ctx, "git", "-C", root, "ls-files", "-z")
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files in %s: %w", root, err)
	}
	var paths []string
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func PrivateHostnameFindings(root string, paths []string) ([]string, error) {
	var findings []string
	for _, path := range paths {
		absolutePath := filepath.Join(root, filepath.FromSlash(path))
		info, err := os.Lstat(absolutePath)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(absolutePath)
		if err != nil {
			return nil, err
		}
		for index, line := range bytes.Split(content, []byte("\n")) {
			if holdsPrivateHostname(line) {
				findings = append(findings, fmt.Sprintf("%s:%d", path, index+1))
			}
		}
	}
	return findings, nil
}

func holdsPrivateHostname(line []byte) bool {
	for _, pattern := range privateHostnamePatterns {
		if pattern.Match(line) {
			return true
		}
	}
	return false
}
