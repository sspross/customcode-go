package statusline

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
)

const (
	MaxPayloadBytes = 1 << 20
	partSeparator   = " · "
	homeDisplay     = "~"
	rootDisplay     = "/"
	unknownDisplay  = "."
	reportingMark   = "\x1b[38;5;40m◧\x1b[0m"
)

func Line(payload []byte, homeDirectory string, reporting bool) string {
	fields := object(payload)
	var parts []string
	if reporting {
		parts = append(parts, reportingMark)
	}
	if model := modelName(fields); model != "" {
		parts = append(parts, model)
	}
	parts = append(parts, strconv.Itoa(contextUsedPercent(fields))+"%", displayDirectory(fields, homeDirectory))
	return strings.Join(parts, partSeparator)
}

func object(payload []byte) map[string]any {
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil
	}
	return fields
}

func section(fields map[string]any, name string) map[string]any {
	nested, _ := fields[name].(map[string]any)
	return nested
}

func printable(fields map[string]any, name string) string {
	text, _ := fields[name].(string)
	return strings.TrimSpace(strings.Map(func(character rune) rune {
		if unicode.IsPrint(character) {
			return character
		}
		return -1
	}, text))
}

func modelName(fields map[string]any) string {
	model := section(fields, "model")
	if id := printable(model, "id"); id != "" {
		return id
	}
	return printable(model, "display_name")
}

func contextUsedPercent(fields map[string]any) int {
	used, _ := section(fields, "context_window")["used_percentage"].(float64)
	return int(min(max(used, 0), 100))
}

func displayDirectory(fields map[string]any, homeDirectory string) string {
	directory := printable(section(fields, "workspace"), "current_dir")
	if directory == "" {
		directory = printable(fields, "cwd")
	}
	if directory == "" {
		return unknownDisplay
	}
	trimmed := strings.TrimRight(directory, "/")
	if trimmed == "" {
		return rootDisplay
	}
	if homeDirectory != "" && trimmed == strings.TrimRight(homeDirectory, "/") {
		return homeDisplay
	}
	return trimmed[strings.LastIndex(trimmed, "/")+1:]
}
