package openapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	jsonContentType = "application/json"
	bodyRoot        = "$"
	formatDateTime  = "date-time"
	typeArray       = "array"
	typeBoolean     = "boolean"
	typeInteger     = "integer"
	typeNull        = "null"
	typeNumber      = "number"
	typeObject      = "object"
	typeString      = "string"
)

var keywordsWithoutACheck = []string{"title", "default", "description", "discriminator"}

type responseDocument struct {
	Paths map[string]map[string]struct {
		Responses map[string]struct {
			Content map[string]struct {
				Schema json.RawMessage `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"paths"`
	Components struct {
		Schemas map[string]json.RawMessage `json:"schemas"`
	} `json:"components"`
}

type responseCheck struct {
	components map[string]json.RawMessage
	findings   []string
}

func ResponseFindings(document []byte, method, path string, status int, body []byte) ([]string, error) {
	var parsed responseDocument
	if err := json.Unmarshal(document, &parsed); err != nil {
		return nil, fmt.Errorf("parse the OpenAPI document: %w", err)
	}
	operation, found := parsed.Paths[path][strings.ToLower(method)]
	if !found {
		return nil, fmt.Errorf("%s %s is no operation of the document", method, path)
	}
	response, found := operation.Responses[strconv.Itoa(status)]
	if !found {
		return nil, fmt.Errorf("%s %s: the document has no answer with status %d", method, path, status)
	}
	content, found := response.Content[jsonContentType]
	if !found {
		if len(body) == 0 {
			return nil, nil
		}
		return []string{fmt.Sprintf("%s: the document gives this answer no content, the body has %d bytes", bodyRoot, len(body))}, nil
	}
	value, err := decodeBody(body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	check := &responseCheck{components: parsed.Components.Schemas}
	if err := check.value(bodyRoot, content.Schema, value); err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	return check.findings, nil
}

func decodeBody(body []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("the body is not JSON: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the body holds more than one JSON value")
	}
	return value, nil
}

func (c *responseCheck) found(place, format string, args ...any) {
	c.findings = append(c.findings, place+": "+fmt.Sprintf(format, args...))
}

func (c *responseCheck) fits(place string, rawSchema json.RawMessage, value any) (bool, error) {
	trial := &responseCheck{components: c.components}
	if err := trial.value(place, rawSchema, value); err != nil {
		return false, err
	}
	return len(trial.findings) == 0, nil
}

func (c *responseCheck) value(place string, rawSchema json.RawMessage, value any) error {
	var keywords map[string]json.RawMessage
	if err := json.Unmarshal(rawSchema, &keywords); err != nil {
		return fmt.Errorf("schema at %s is no object: %w", place, err)
	}
	for _, keyword := range sortedKeys(keywords) {
		if err := c.keyword(place, keyword, keywords, value); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys(object map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func (c *responseCheck) keyword(place, keyword string, keywords map[string]json.RawMessage, value any) error {
	raw := keywords[keyword]
	switch keyword {
	case "$ref":
		return c.reference(place, raw, value)
	case "type":
		return c.typeOf(place, raw, value)
	case "format":
		return c.format(place, raw, value)
	case "enum":
		return c.enum(place, raw, value)
	case "const":
		return c.constant(place, raw, value)
	case "anyOf", "oneOf":
		return c.alternatives(place, keyword, raw, value)
	case "properties":
		return c.properties(place, raw, value)
	case "required":
		return c.required(place, raw, value)
	case "additionalProperties":
		return c.additionalProperties(place, raw, keywords["properties"], value)
	case "items":
		return c.items(place, raw, value)
	case "minItems":
		return c.minItems(place, raw, value)
	case "minLength", "maxLength":
		return c.length(place, keyword, raw, value)
	case "pattern":
		return c.pattern(place, raw, value)
	}
	if slices.Contains(keywordsWithoutACheck, keyword) {
		return nil
	}
	return fmt.Errorf("schema at %s uses the keyword %q, which the check does not know", place, keyword)
}

func (c *responseCheck) reference(place string, raw json.RawMessage, value any) error {
	var reference string
	if err := json.Unmarshal(raw, &reference); err != nil {
		return fmt.Errorf("$ref at %s: %w", place, err)
	}
	name, isComponent := strings.CutPrefix(reference, componentReferencePrefix)
	component, found := c.components[name]
	if !isComponent || !found {
		return fmt.Errorf("$ref at %s names %q, which is no component schema", place, reference)
	}
	return c.value(place, component, value)
}

func jsonTypeOf(value any) string {
	switch typed := value.(type) {
	case nil:
		return typeNull
	case bool:
		return typeBoolean
	case string:
		return typeString
	case json.Number:
		if _, err := strconv.ParseInt(typed.String(), 10, 64); err == nil {
			return typeInteger
		}
		return typeNumber
	case []any:
		return typeArray
	default:
		return typeObject
	}
}

func (c *responseCheck) typeOf(place string, raw json.RawMessage, value any) error {
	var want string
	if err := json.Unmarshal(raw, &want); err != nil {
		return fmt.Errorf("type at %s: %w", place, err)
	}
	got := jsonTypeOf(value)
	if got != want && (want != typeNumber || got != typeInteger) {
		c.found(place, "is %s, want %s", got, want)
	}
	return nil
}

func (c *responseCheck) format(place string, raw json.RawMessage, value any) error {
	var format string
	if err := json.Unmarshal(raw, &format); err != nil {
		return fmt.Errorf("format at %s: %w", place, err)
	}
	text, isString := value.(string)
	if format != formatDateTime || !isString {
		return nil
	}
	if _, err := time.Parse(time.RFC3339Nano, text); err != nil {
		c.found(place, "%q is no date-time", text)
	}
	return nil
}

func sameJSON(raw json.RawMessage, value any) (bool, error) {
	wanted, err := decodeBody(raw)
	if err != nil {
		return false, err
	}
	wantedText, err := json.Marshal(wanted)
	if err != nil {
		return false, fmt.Errorf("encode: %w", err)
	}
	valueText, err := json.Marshal(value)
	if err != nil {
		return false, fmt.Errorf("encode: %w", err)
	}
	return bytes.Equal(wantedText, valueText), nil
}

func shown(value any) string {
	text, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(text)
}

func (c *responseCheck) enum(place string, raw json.RawMessage, value any) error {
	var allowed []json.RawMessage
	if err := json.Unmarshal(raw, &allowed); err != nil {
		return fmt.Errorf("enum at %s: %w", place, err)
	}
	for _, candidate := range allowed {
		same, err := sameJSON(candidate, value)
		if err != nil {
			return fmt.Errorf("enum at %s: %w", place, err)
		}
		if same {
			return nil
		}
	}
	c.found(place, "%s is none of the enum values", shown(value))
	return nil
}

func (c *responseCheck) constant(place string, raw json.RawMessage, value any) error {
	same, err := sameJSON(raw, value)
	if err != nil {
		return fmt.Errorf("const at %s: %w", place, err)
	}
	if !same {
		c.found(place, "is %s, want the constant %s", shown(value), string(raw))
	}
	return nil
}

func (c *responseCheck) alternatives(place, keyword string, raw json.RawMessage, value any) error {
	var alternatives []json.RawMessage
	if err := json.Unmarshal(raw, &alternatives); err != nil {
		return fmt.Errorf("%s at %s: %w", keyword, place, err)
	}
	fitting := 0
	for _, alternative := range alternatives {
		fits, err := c.fits(place, alternative, value)
		if err != nil {
			return err
		}
		if fits {
			fitting++
		}
	}
	switch {
	case fitting == 0:
		c.found(place, "fits none of the %s schemas", keyword)
	case fitting > 1 && keyword == "oneOf":
		c.found(place, "fits %d of the oneOf schemas, want exactly one", fitting)
	}
	return nil
}

func (c *responseCheck) properties(place string, raw json.RawMessage, value any) error {
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(raw, &properties); err != nil {
		return fmt.Errorf("properties at %s: %w", place, err)
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return nil
	}
	for _, name := range sortedKeys(properties) {
		member, present := object[name]
		if !present {
			continue
		}
		if err := c.value(place+"."+name, properties[name], member); err != nil {
			return err
		}
	}
	return nil
}

func (c *responseCheck) required(place string, raw json.RawMessage, value any) error {
	var required []string
	if err := json.Unmarshal(raw, &required); err != nil {
		return fmt.Errorf("required at %s: %w", place, err)
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return nil
	}
	for _, name := range required {
		if _, present := object[name]; !present {
			c.found(place, "required property %q is missing", name)
		}
	}
	return nil
}

func (c *responseCheck) additionalProperties(place string, raw, rawProperties json.RawMessage, value any) error {
	var declared map[string]json.RawMessage
	if len(rawProperties) != 0 {
		if err := json.Unmarshal(rawProperties, &declared); err != nil {
			return fmt.Errorf("properties at %s: %w", place, err)
		}
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return nil
	}
	var allowed bool
	isSwitch := json.Unmarshal(raw, &allowed) == nil
	names := make([]string, 0, len(object))
	for name := range object {
		if _, isDeclared := declared[name]; !isDeclared {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		switch {
		case isSwitch && !allowed:
			c.found(place, "property %q is not in the schema", name)
		case !isSwitch:
			if err := c.value(place+"."+name, raw, object[name]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *responseCheck) items(place string, raw json.RawMessage, value any) error {
	list, isArray := value.([]any)
	if !isArray {
		return nil
	}
	for index, item := range list {
		if err := c.value(place+"["+strconv.Itoa(index)+"]", raw, item); err != nil {
			return err
		}
	}
	return nil
}

func (c *responseCheck) minItems(place string, raw json.RawMessage, value any) error {
	var minimum int
	if err := json.Unmarshal(raw, &minimum); err != nil {
		return fmt.Errorf("minItems at %s: %w", place, err)
	}
	if list, isArray := value.([]any); isArray && len(list) < minimum {
		c.found(place, "has %d items, want at least %d", len(list), minimum)
	}
	return nil
}

func (c *responseCheck) length(place, keyword string, raw json.RawMessage, value any) error {
	var bound int
	if err := json.Unmarshal(raw, &bound); err != nil {
		return fmt.Errorf("%s at %s: %w", keyword, place, err)
	}
	text, isString := value.(string)
	if !isString {
		return nil
	}
	characters := utf8.RuneCountInString(text)
	switch {
	case keyword == "minLength" && characters < bound:
		c.found(place, "has %d characters, want at least %d", characters, bound)
	case keyword == "maxLength" && characters > bound:
		c.found(place, "has %d characters, want at most %d", characters, bound)
	}
	return nil
}

func (c *responseCheck) pattern(place string, raw json.RawMessage, value any) error {
	var pattern string
	if err := json.Unmarshal(raw, &pattern); err != nil {
		return fmt.Errorf("pattern at %s: %w", place, err)
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("pattern at %s: %w", place, err)
	}
	if text, isString := value.(string); isString && !expression.MatchString(text) {
		c.found(place, "does not match the pattern %s", pattern)
	}
	return nil
}
