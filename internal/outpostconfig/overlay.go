package outpostconfig

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	configDirPermissions   = 0o755
	carriedFilePermissions = 0o644
	stagingInfix           = ".customcode-staging-"
	stagingRandomBytes     = 6
	skillsDirectoryPrefix  = configpath.SkillsPrefix + "/"
)

type manifest struct {
	Paths []string `json:"paths"`
}

func overlay(configDir string, h harness.Harness, carried payload) (err error) {
	if err := os.MkdirAll(configDir, configDirPermissions); err != nil {
		return fmt.Errorf("create the Config Dir: %w", err)
	}
	root, err := os.OpenRoot(configDir)
	if err != nil {
		return fmt.Errorf("open the Config Dir: %w", err)
	}
	defer func() { _ = root.Close() }()

	wanted := map[string][]byte{}
	for _, file := range carried.files {
		if isLeftToTheMachine(h, file.path) {
			continue
		}
		wanted[file.path] = file.content
	}
	listed := map[string]bool{}
	for _, earlier := range earlierManifest(root) {
		if configpath.PathError(earlier) == "" && !isLeftToTheMachine(h, earlier) {
			listed[earlier] = true
		}
	}
	defer func() {
		err = errors.Join(err, writeManifest(root, listed))
	}()

	for earlier := range listed {
		if _, stillCarried := wanted[earlier]; stillCarried || !strings.HasPrefix(earlier, skillsDirectoryPrefix) {
			continue
		}
		if err := removeEarlierFile(root, earlier); err != nil {
			return fmt.Errorf("remove %s: %w", earlier, err)
		}
		delete(listed, earlier)
	}
	for _, filePath := range slices.Sorted(mapKeys(wanted)) {
		if err := writeAtomically(root, filePath, wanted[filePath]); err != nil {
			return fmt.Errorf("write %s: %w", filePath, err)
		}
		listed[filePath] = true
	}
	return nil
}

func mapKeys(files map[string][]byte) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for key := range files {
			if !yield(key) {
				return
			}
		}
	}
}

func isLeftToTheMachine(h harness.Harness, relative string) bool {
	if configpath.IsMachineLocalFor(h, relative) {
		return true
	}
	inSkills, isSkillPath := strings.CutPrefix(relative, skillsDirectoryPrefix)
	if !isSkillPath {
		return false
	}
	skillDirectory, _, _ := strings.Cut(inSkills, "/")
	for _, runtimeOwned := range h.RuntimeOwnedSkillDirs {
		if strings.EqualFold(skillDirectory, runtimeOwned) {
			return true
		}
	}
	return false
}

func earlierManifest(root *os.Root) []string {
	content, err := root.ReadFile(outpostpath.ManifestFilename)
	if err != nil {
		return nil
	}
	var earlier manifest
	if json.Unmarshal(content, &earlier) != nil {
		return nil
	}
	return earlier.Paths
}

func writeManifest(root *os.Root, listed map[string]bool) error {
	current := manifest{Paths: []string{}}
	for filePath := range listed {
		if info, err := root.Lstat(filePath); err == nil && !info.IsDir() {
			current.Paths = append(current.Paths, filePath)
		}
	}
	slices.Sort(current.Paths)
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(current); err != nil {
		return fmt.Errorf("write the manifest: %w", err)
	}
	if err := writeAtomically(root, outpostpath.ManifestFilename, encoded.Bytes()); err != nil {
		return fmt.Errorf("write the manifest: %w", err)
	}
	return nil
}

func removeEarlierFile(root *os.Root, relative string) error {
	info, err := root.Lstat(relative)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := root.Remove(relative); err != nil {
		return err
	}
	for parent := path.Dir(relative); parent != "." && parent != configpath.SkillsPrefix; parent = path.Dir(parent) {
		if root.Remove(parent) != nil {
			break
		}
	}
	return nil
}

func writeAtomically(root *os.Root, relative string, content []byte) error {
	if parent := path.Dir(relative); parent != "." {
		if err := root.MkdirAll(parent, configDirPermissions); err != nil {
			return err
		}
	}
	staging := stagingName(relative)
	if err := root.WriteFile(staging, content, carriedFilePermissions); err != nil {
		_ = root.Remove(staging)
		return err
	}
	if err := root.Chmod(staging, carriedFilePermissions); err != nil {
		_ = root.Remove(staging)
		return err
	}
	if err := root.Rename(staging, relative); err != nil {
		_ = root.Remove(staging)
		return err
	}
	return nil
}

func stagingName(name string) string {
	random := make([]byte, stagingRandomBytes)
	_, _ = rand.Read(random)
	return name + stagingInfix + hex.EncodeToString(random)
}
