package notebook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	maxBodyBytes         = 1 << 20
	maxTitleCharacters   = 200
	maxBodyCharacters    = 100_000
	notFoundDetail       = "Not Found"
	unparsableBodyDetail = "Cannot parse request body"
	bodyLocation         = "body"
	payloadLocation      = "payload"
	queryLocation        = "query"
	pathLocation         = "path"
	stringTypeMessage    = "Input should be a valid string"
	integerTypeMessage   = "Input should be a valid integer"
	integerParseMessage  = "Input should be a valid integer, unable to parse string as an integer"
)

type refusal struct {
	status int
	detail string
}

func (r refusal) Error() string {
	return r.detail
}

var errNotFound = refusal{status: http.StatusNotFound, detail: notFoundDetail}

type validationFinding struct {
	Type     string `json:"type"`
	Location []any  `json:"loc"`
	Message  string `json:"msg"`
}

type validationBody struct {
	Detail []validationFinding `json:"detail"`
}

type bodyFields struct {
	fields   map[string]json.RawMessage
	findings []validationFinding
}

func writeFindings(writer http.ResponseWriter, findings []validationFinding) {
	httpserver.WriteJSON(writer, http.StatusUnprocessableEntity, validationBody{Detail: findings})
}

func writeFailure(writer http.ResponseWriter, request *http.Request, err error) {
	var refused refusal
	if errors.As(err, &refused) {
		httpserver.WriteDetail(writer, refused.status, refused.detail)
		return
	}
	httpserver.WriteInternalError(writer, request, err)
}

func writeUnparsableInteger(writer http.ResponseWriter, location, name string) {
	writeFindings(writer, []validationFinding{{Type: "int_parsing", Location: []any{location, name}, Message: integerParseMessage}})
}

func pathID(writer http.ResponseWriter, request *http.Request, name string) (id int, isValid bool) {
	id, err := strconv.Atoi(request.PathValue(name))
	if err != nil {
		writeUnparsableInteger(writer, pathLocation, name)
		return 0, false
	}
	return id, true
}

func queryID(writer http.ResponseWriter, request *http.Request, name string) (id *int, isValid bool) {
	given := request.URL.Query().Get(name)
	if given == "" {
		return nil, true
	}
	parsed, err := strconv.Atoi(given)
	if err != nil {
		writeUnparsableInteger(writer, queryLocation, name)
		return nil, false
	}
	return &parsed, true
}

func readBody(writer http.ResponseWriter, request *http.Request) (body *bodyFields, isValid bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxBodyBytes))
	if err != nil || !json.Valid(raw) {
		httpserver.WriteDetail(writer, http.StatusBadRequest, unparsableBodyDetail)
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		writeFindings(writer, []validationFinding{{
			Type:     "model_attributes_type",
			Location: []any{bodyLocation, payloadLocation},
			Message:  "Input should be a valid dictionary or object to extract fields from",
		}})
		return nil, false
	}
	return &bodyFields{fields: fields}, true
}

func (b *bodyFields) found(findingType, message string, location ...any) {
	b.findings = append(b.findings, validationFinding{
		Type: findingType, Location: append([]any{bodyLocation, payloadLocation}, location...), Message: message,
	})
}

func (b *bodyFields) refused(writer http.ResponseWriter) bool {
	if len(b.findings) == 0 {
		return false
	}
	writeFindings(writer, b.findings)
	return true
}

func isNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

func (b *bodyFields) text(name string, isRequired bool, minCharacters, maxCharacters int) string {
	raw, sent := b.fields[name]
	if !sent {
		if isRequired {
			b.found("missing", "Field required", name)
		}
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || isNull(raw) {
		b.found("string_type", stringTypeMessage, name)
		return ""
	}
	switch length := utf8.RuneCountInString(text); {
	case length < minCharacters:
		b.found("string_too_short", fmt.Sprintf("String should have at least %d character", minCharacters), name)
	case length > maxCharacters:
		b.found("string_too_long", fmt.Sprintf("String should have at most %d characters", maxCharacters), name)
	}
	return text
}

func (b *bodyFields) itemType() api.Type {
	const name = "type"
	raw, sent := b.fields[name]
	if !sent {
		b.found("missing", "Field required", name)
		return ""
	}
	var given string
	_ = json.Unmarshal(raw, &given)
	switch itemType := api.Type(given); itemType {
	case api.TypeTodo, api.TypePrompt:
		return itemType
	}
	b.found("enum", fmt.Sprintf("Input should be '%s' or '%s'", api.TypeTodo, api.TypePrompt), name)
	return ""
}

func (b *bodyFields) scope() *string {
	const name = "scope"
	raw, sent := b.fields[name]
	if !sent || isNull(raw) {
		return nil
	}
	var scope string
	if err := json.Unmarshal(raw, &scope); err != nil {
		b.found("string_type", stringTypeMessage, name)
		return nil
	}
	return &scope
}

func (b *bodyFields) projectID() *int {
	const name = "project_id"
	raw, sent := b.fields[name]
	if !sent || isNull(raw) {
		return nil
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		b.found("int_type", integerTypeMessage, name)
		return nil
	}
	return &id
}

func (b *bodyFields) todoIDs() []int {
	const name = "todo_ids"
	raw, sent := b.fields[name]
	if !sent {
		b.found("missing", "Field required", name)
		return nil
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(raw, &elements); err != nil || isNull(raw) {
		b.found("list_type", "Input should be a valid list", name)
		return nil
	}
	ids := make([]int, 0, len(elements))
	for index, element := range elements {
		var id int
		if err := json.Unmarshal(element, &id); err != nil || isNull(element) {
			b.found("int_type", integerTypeMessage, name, index)
			continue
		}
		ids = append(ids, id)
	}
	return ids
}
