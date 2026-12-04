package agentconfig

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/sspross/customcode-go/internal/docblock"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	seededSettingsBlockName = "seeded-settings"
	noSeededKeys            = "no key"
)

func ReplaceSeededSettingsDocBlock(page string) (string, error) {
	table, err := SeededSettingsTable(Tree(), harness.All())
	if err != nil {
		return "", err
	}
	return docblock.Replace(page, seededSettingsBlockName, table)
}

func SeededSettingsTable(tree fs.FS, harnesses []harness.Harness) (string, error) {
	var table strings.Builder
	table.WriteString("| Harness | Seeded settings file | What the seed sets |\n| --- | --- | --- |\n")
	for _, each := range harnesses {
		content, err := fs.ReadFile(tree, each.Key+"/"+each.SettingsPath)
		if err != nil {
			return "", fmt.Errorf("seeded settings of %s: %w", each.Label, err)
		}
		settings := map[string]any{}
		switch each.SettingsFormat {
		case harness.SettingsFormatTOML:
			_, err = toml.Decode(string(content), &settings)
		default:
			err = json.Unmarshal(content, &settings)
		}
		if err != nil {
			return "", fmt.Errorf("seeded settings of %s: %w", each.Label, err)
		}
		entries, err := seededEntries("", settings)
		if err != nil {
			return "", fmt.Errorf("seeded settings of %s: %w", each.Label, err)
		}
		set := noSeededKeys
		if len(entries) > 0 {
			set = strings.Join(entries, "<br>")
		}
		table.WriteString("| " + each.Label + " | `" + each.SettingsPath + "` | " + set + " |\n")
	}
	return table.String(), nil
}

func seededEntries(prefix string, settings map[string]any) ([]string, error) {
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var entries []string
	for _, key := range keys {
		if nested, isObject := settings[key].(map[string]any); isObject {
			below, err := seededEntries(prefix+key+".", nested)
			if err != nil {
				return nil, err
			}
			entries = append(entries, below...)
			continue
		}
		value, err := json.Marshal(settings[key])
		if err != nil {
			return nil, err
		}
		entries = append(entries, "`"+prefix+key+"` = `"+string(value)+"`")
	}
	return entries, nil
}
