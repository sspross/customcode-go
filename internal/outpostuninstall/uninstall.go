package outpostuninstall

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

type ConfigDir struct {
	Harness    harness.Harness
	Existed    bool
	Failed     bool
	NoManifest bool
	LeftTilde  []string
}

type Link struct {
	PathTilde           string
	Removed             bool
	RestoredFromTilde   string
	BlockedAsideTilde   string
	OtherAsidesTilde    []string
	MergedSettingsTilde string
	MergedSettingsKeys  []string
	MergedSettingsGone  bool
}

type Report struct {
	OutpostDirectoryExisted bool
	ConfigDirs              []ConfigDir
	Links                   []Link
}

func RemoveFiles(homeDirectory string) (Report, error) {
	var report Report
	var failures []error
	for _, each := range harness.All() {
		if each.ConfigDirLinkTilde != "" {
			link, err := removeLink(homeDirectory, each)
			report.Links = append(report.Links, link)
			failures = append(failures, err)
		}
		configDir, err := removeConfigDir(homeDirectory, each)
		report.ConfigDirs = append(report.ConfigDirs, configDir)
		failures = append(failures, err)
	}
	outpostDirectory := outpostpath.Directory(homeDirectory)
	if _, err := os.Lstat(outpostDirectory); err == nil {
		report.OutpostDirectoryExisted = true
	}
	failures = append(failures, os.RemoveAll(outpostDirectory))
	_ = os.Remove(filepath.Dir(outpostDirectory))
	return report, errors.Join(failures...)
}

func removeConfigDir(homeDirectory string, h harness.Harness) (ConfigDir, error) {
	configDir := ConfigDir{Harness: h}
	root := outpostpath.FromTilde(homeDirectory, h.ConfigDirTargetTilde)
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return configDir, nil
	}
	configDir.Existed = true
	manifestPath := filepath.Join(root, outpostpath.ManifestFilename)
	applied, hasManifest := appliedPaths(manifestPath)
	if !hasManifest {
		configDir.NoManifest = true
		return configDir, nil
	}
	var failures []error
	for _, relative := range applied {
		if configpath.PathError(relative) != "" || configpath.IsMachineLocalFor(h, relative) {
			continue
		}
		failures = append(failures, removeAppliedFile(root, relative))
	}
	failures = append(failures,
		removeIfThere(filepath.Join(root, configpath.ReservedRootName)),
		removeIfThere(manifestPath),
	)
	if entries, err := os.ReadDir(root); err == nil {
		for _, entry := range entries {
			configDir.LeftTilde = append(configDir.LeftTilde, h.ConfigDirTargetTilde+"/"+entry.Name())
		}
		if len(entries) == 0 {
			failures = append(failures, os.Remove(root))
		}
	}
	err = errors.Join(failures...)
	configDir.Failed = err != nil
	return configDir, err
}

func appliedPaths(manifestPath string) ([]string, bool) {
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, false
	}
	var manifest struct {
		Paths []string `json:"paths"`
	}
	if json.Unmarshal(content, &manifest) != nil {
		return nil, false
	}
	return manifest.Paths, true
}

func removeIfThere(filePath string) error {
	err := os.Remove(filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func removeAppliedFile(root, relative string) error {
	filePath := filepath.Join(root, filepath.FromSlash(relative))
	for parent := path.Dir(relative); parent != "."; parent = path.Dir(parent) {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(parent)))
		if err != nil || !info.IsDir() {
			return nil
		}
	}
	info, err := os.Lstat(filePath)
	if err != nil || info.IsDir() {
		return nil
	}
	if err := os.Remove(filePath); err != nil {
		return err
	}
	for parent := path.Dir(relative); parent != "."; parent = path.Dir(parent) {
		if os.Remove(filepath.Join(root, filepath.FromSlash(parent))) != nil {
			break
		}
	}
	return nil
}

func removeLink(homeDirectory string, h harness.Harness) (Link, error) {
	link := Link{PathTilde: h.ConfigDirLinkTilde, MergedSettingsTilde: h.SettingsMergeTargetTilde}
	settingsFailure := undoSettingsMerge(homeDirectory, h, &link)
	linkFailure := undoLink(homeDirectory, h, &link)
	if link.MergedSettingsGone {
		removeEmptyDirectoriesBelow(homeDirectory, filepath.Dir(outpostpath.FromTilde(homeDirectory, h.SettingsMergeTargetTilde)))
	}
	return link, errors.Join(settingsFailure, linkFailure)
}

func undoLink(homeDirectory string, h harness.Harness, link *Link) error {
	linkPath := outpostpath.FromTilde(homeDirectory, h.ConfigDirLinkTilde)
	target := outpostpath.FromTilde(homeDirectory, h.ConfigDirTargetTilde)

	if pointsAt(linkPath, target) {
		if err := os.Remove(linkPath); err != nil {
			return err
		}
		link.Removed = true
	}
	asideTilde := h.ConfigDirLinkTilde + outpostpath.AsideSuffix
	asidePath := linkPath + outpostpath.AsideSuffix
	numbered, _ := filepath.Glob(asidePath + ".*")
	for _, other := range numbered {
		link.OtherAsidesTilde = append(link.OtherAsidesTilde, path.Dir(h.ConfigDirLinkTilde)+"/"+filepath.Base(other))
	}
	if _, err := os.Lstat(asidePath); err != nil {
		return nil
	}
	if _, err := os.Lstat(linkPath); !errors.Is(err, fs.ErrNotExist) {
		link.BlockedAsideTilde = asideTilde
		return nil
	}
	if err := os.Rename(asidePath, linkPath); err != nil {
		return err
	}
	link.RestoredFromTilde = asideTilde
	return nil
}

func pointsAt(linkPath, target string) bool {
	info, err := os.Lstat(linkPath)
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	destination, err := os.Readlink(linkPath)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(destination) {
		destination = filepath.Join(filepath.Dir(linkPath), destination)
	}
	if filepath.Clean(destination) == filepath.Clean(target) {
		return true
	}
	resolvedDestination, err := filepath.EvalSymlinks(destination)
	if err != nil {
		return false
	}
	resolvedTarget, err := filepath.EvalSymlinks(target)
	return err == nil && resolvedDestination == resolvedTarget
}

func undoSettingsMerge(homeDirectory string, h harness.Harness, link *Link) error {
	if h.SettingsMergeTargetTilde == "" {
		return nil
	}
	carried := topLevelValues(filepath.Join(outpostpath.FromTilde(homeDirectory, h.ConfigDirTargetTilde), filepath.FromSlash(h.SettingsPath)))
	mergedPath := outpostpath.FromTilde(homeDirectory, h.SettingsMergeTargetTilde)
	merged := topLevelValues(mergedPath)
	var keys []string
	holdsOnlyWhatWasMerged := len(merged) != 0
	for key, value := range merged {
		carriedValue, isCarried := carried[key]
		if isCarried {
			keys = append(keys, key)
		}
		if !isCarried || !reflect.DeepEqual(value, carriedValue) {
			holdsOnlyWhatWasMerged = false
		}
	}
	slices.Sort(keys)
	link.MergedSettingsKeys = keys
	if !holdsOnlyWhatWasMerged || !isRegularFile(mergedPath) {
		return nil
	}
	if err := os.Remove(mergedPath); err != nil {
		return err
	}
	link.MergedSettingsKeys = nil
	link.MergedSettingsGone = true
	return nil
}

func isRegularFile(filePath string) bool {
	info, err := os.Lstat(filePath)
	return err == nil && info.Mode().IsRegular()
}

func removeEmptyDirectoriesBelow(homeDirectory, directory string) {
	for directory != homeDirectory && strings.HasPrefix(directory, homeDirectory+string(filepath.Separator)) {
		if os.Remove(directory) != nil {
			return
		}
		directory = filepath.Dir(directory)
	}
}

func topLevelValues(jsonPath string) map[string]any {
	content, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil
	}
	var object map[string]any
	if json.Unmarshal(content, &object) != nil {
		return nil
	}
	return object
}
