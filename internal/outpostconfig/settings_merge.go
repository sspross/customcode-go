package outpostconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
)

const (
	mergedSettingsPermissions = 0o600
	settingsIndent            = "  "
)

var errCarriedSettingsHoldNoObject = errors.New("the carried settings file does not hold a JSON object")

type settingsObject struct {
	keys   []string
	values map[string]json.RawMessage
}

func mergeSettings(carriedPath, realPath string) error {
	if info, err := os.Stat(carriedPath); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	carriedContent, err := os.ReadFile(carriedPath)
	if err != nil {
		return err
	}
	carried, isObject := parseSettingsObject(carriedContent)
	if !isObject {
		return errCarriedSettingsHoldNoObject
	}
	merged, permissions, err := readRealSettings(realPath)
	if err != nil {
		return err
	}
	if merged == nil {
		merged = &settingsObject{values: map[string]json.RawMessage{}}
		if _, err := os.Lstat(realPath); err == nil {
			if err := os.Rename(realPath, unusedAsidePath(realPath)); err != nil {
				return err
			}
		}
		merged.overlay(carried)
	} else if !merged.overlay(carried) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(realPath), configDirPermissions); err != nil {
		return err
	}
	return writeBesideAndRename(realPath, merged.render(), permissions)
}

func readRealSettings(realPath string) (*settingsObject, fs.FileMode, error) {
	info, err := os.Stat(realPath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, mergedSettingsPermissions, nil
	}
	content, err := os.ReadFile(realPath)
	if err != nil {
		return nil, 0, err
	}
	parsed, isObject := parseSettingsObject(content)
	if !isObject {
		return nil, mergedSettingsPermissions, nil
	}
	return &parsed, info.Mode().Perm(), nil
}

func parseSettingsObject(content []byte) (settingsObject, bool) {
	parsed := settingsObject{values: map[string]json.RawMessage{}}
	decoder := json.NewDecoder(bytes.NewReader(content))
	if opening, err := decoder.Token(); err != nil || opening != json.Delim('{') {
		return parsed, false
	}
	for decoder.More() {
		token, err := decoder.Token()
		key, isKey := token.(string)
		if err != nil || !isKey {
			return parsed, false
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return parsed, false
		}
		if _, seen := parsed.values[key]; !seen {
			parsed.keys = append(parsed.keys, key)
		}
		parsed.values[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return parsed, false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return parsed, false
	}
	return parsed, true
}

func (object *settingsObject) overlay(carried settingsObject) (changed bool) {
	for _, key := range carried.keys {
		present, held := object.values[key]
		if held && sameJSONValue(present, carried.values[key]) {
			continue
		}
		if !held {
			object.keys = append(object.keys, key)
		}
		object.values[key] = carried.values[key]
		changed = true
	}
	return changed
}

func sameJSONValue(one, other json.RawMessage) bool {
	var first, second any
	if json.Unmarshal(one, &first) != nil || json.Unmarshal(other, &second) != nil {
		return false
	}
	return reflect.DeepEqual(first, second)
}

func (object *settingsObject) render() []byte {
	var rendered bytes.Buffer
	rendered.WriteString("{")
	for index, key := range object.keys {
		if index > 0 {
			rendered.WriteString(",")
		}
		rendered.WriteString("\n" + settingsIndent)
		rendered.Write(quotedJSONString(key))
		rendered.WriteString(": ")
		_ = json.Indent(&rendered, object.values[key], settingsIndent, settingsIndent)
	}
	if len(object.keys) > 0 {
		rendered.WriteString("\n")
	}
	rendered.WriteString("}\n")
	return rendered.Bytes()
}

func quotedJSONString(value string) []byte {
	var quoted bytes.Buffer
	encoder := json.NewEncoder(&quoted)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return bytes.TrimSuffix(quoted.Bytes(), []byte("\n"))
}

func writeBesideAndRename(filePath string, content []byte, permissions fs.FileMode) error {
	staging := filepath.Join(filepath.Dir(filePath), "."+stagingName(filepath.Base(filePath)))
	if err := os.WriteFile(staging, content, permissions); err != nil {
		_ = os.Remove(staging)
		return err
	}
	if err := os.Chmod(staging, permissions); err != nil {
		_ = os.Remove(staging)
		return err
	}
	if err := os.Rename(staging, filePath); err != nil {
		_ = os.Remove(staging)
		return err
	}
	return nil
}
