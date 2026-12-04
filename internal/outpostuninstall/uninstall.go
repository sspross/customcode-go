package outpostuninstall

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

type ConfigDir struct {
	Harness   harness.Harness
	Existed   bool
	Failed    bool
	KeptTilde []string
}

type Link struct {
	PathTilde           string
	Removed             bool
	RestoredFromTilde   string
	BlockedAsideTilde   string
	OtherAsidesTilde    []string
	MergedSettingsTilde string
	MergedSettingsKeys  []string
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
	kept, err := removeAllButMachineLocal(h, root, "")
	for _, relative := range kept {
		configDir.KeptTilde = append(configDir.KeptTilde, h.ConfigDirTargetTilde+"/"+relative)
	}
	configDir.Failed = err != nil
	return configDir, err
}

func removeAllButMachineLocal(h harness.Harness, root, relativeDirectory string) ([]string, error) {
	directory := filepath.Join(root, filepath.FromSlash(relativeDirectory))
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var kept []string
	var failures []error
	for _, entry := range entries {
		relative := path.Join(relativeDirectory, entry.Name())
		switch {
		case configpath.IsMachineLocalFor(h, relative):
			kept = append(kept, relative)
		case entry.IsDir():
			keptBelow, err := removeAllButMachineLocal(h, root, relative)
			kept = append(kept, keptBelow...)
			failures = append(failures, err)
		default:
			failures = append(failures, os.Remove(filepath.Join(directory, entry.Name())))
		}
	}
	if len(kept) == 0 && errors.Join(failures...) == nil {
		failures = append(failures, os.Remove(directory))
	}
	return kept, errors.Join(failures...)
}

func removeLink(homeDirectory string, h harness.Harness) (Link, error) {
	link := Link{PathTilde: h.ConfigDirLinkTilde, MergedSettingsTilde: h.SettingsMergeTargetTilde}
	linkPath := outpostpath.FromTilde(homeDirectory, h.ConfigDirLinkTilde)
	target := outpostpath.FromTilde(homeDirectory, h.ConfigDirTargetTilde)
	link.MergedSettingsKeys = mergedSettingsKeys(homeDirectory, h)

	if pointsAt(linkPath, target) {
		if err := os.Remove(linkPath); err != nil {
			return link, err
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
		return link, nil
	}
	if _, err := os.Lstat(linkPath); !errors.Is(err, fs.ErrNotExist) {
		link.BlockedAsideTilde = asideTilde
		return link, nil
	}
	if err := os.Rename(asidePath, linkPath); err != nil {
		return link, err
	}
	link.RestoredFromTilde = asideTilde
	return link, nil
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

func mergedSettingsKeys(homeDirectory string, h harness.Harness) []string {
	if h.SettingsMergeTargetTilde == "" {
		return nil
	}
	carried := topLevelKeys(filepath.Join(outpostpath.FromTilde(homeDirectory, h.ConfigDirTargetTilde), filepath.FromSlash(h.SettingsPath)))
	merged := topLevelKeys(outpostpath.FromTilde(homeDirectory, h.SettingsMergeTargetTilde))
	var keys []string
	for _, key := range carried {
		if slices.Contains(merged, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

func topLevelKeys(jsonPath string) []string {
	content, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(content, &object) != nil {
		return nil
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
