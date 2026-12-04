package skillimport

import (
	"encoding/json"
	"strings"
)

const (
	pluginMarketplaceManifestPath = ".claude-plugin/marketplace.json"
	pluginManifestPath            = ".claude-plugin/plugin.json"
	manifestRelativePrefix        = "./"
)

func manifestRelativePath(base string, declared any) (string, bool) {
	text, isText := declared.(string)
	if !isText || !strings.HasPrefix(text, manifestRelativePrefix) {
		return "", false
	}
	var segments []string
	if base != "" {
		segments = strings.Split(base, "/")
	}
	for segment := range strings.SplitSeq(text[len(manifestRelativePrefix):], "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(segments) == 0 {
				return "", false
			}
			segments = segments[:len(segments)-1]
		default:
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/"), true
}

func loadedObject(files map[string]string, path string) (map[string]any, bool) {
	text, found := files[path]
	if !found {
		return nil, false
	}
	var loaded any
	if err := json.Unmarshal([]byte(text), &loaded); err != nil {
		return nil, false
	}
	object, isObject := loaded.(map[string]any)
	return object, isObject
}

func declaredUnder(base string, skills any) []string {
	entries, isList := skills.([]any)
	if !isList {
		return nil
	}
	var directories []string
	for _, entry := range entries {
		if directory, resolved := manifestRelativePath(base, entry); resolved && directory != "" {
			directories = append(directories, directory)
		}
	}
	return directories
}

func isUnset(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case bool:
		return !typed
	case float64:
		return typed == 0
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	}
	return false
}

func marketplaceRoot(marketplace map[string]any) (string, bool) {
	metadata, _ := marketplace["metadata"].(map[string]any)
	pluginRoot := metadata["pluginRoot"]
	if isUnset(pluginRoot) {
		return "", true
	}
	return manifestRelativePath("", pluginRoot)
}

func pluginBase(root string, plugin map[string]any) (string, bool) {
	source, hasSource := plugin["source"]
	if !hasSource || source == nil {
		return root, true
	}
	text, isText := source.(string)
	if !isText {
		return "", false
	}
	if base, resolved := manifestRelativePath(root, text); resolved {
		return base, true
	}
	return manifestRelativePath(root, manifestRelativePrefix+text)
}

func pluginManifestSkillDirectories(files map[string]string) []string {
	var declared []string
	if single, found := loadedObject(files, pluginManifestPath); found {
		declared = append(declared, declaredUnder("", single["skills"])...)
	}
	marketplace, found := loadedObject(files, pluginMarketplaceManifestPath)
	if !found {
		return declared
	}
	root, resolved := marketplaceRoot(marketplace)
	plugins, isList := marketplace["plugins"].([]any)
	if !resolved || !isList {
		return declared
	}
	for _, entry := range plugins {
		plugin, isObject := entry.(map[string]any)
		if !isObject {
			continue
		}
		if base, resolved := pluginBase(root, plugin); resolved {
			declared = append(declared, declaredUnder(base, plugin["skills"])...)
		}
	}
	return declared
}
