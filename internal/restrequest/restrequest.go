package restrequest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	NotFoundDetail       = "Not Found"
	BodyLocation         = "body"
	PayloadLocation      = "payload"
	QueryLocation        = "query"
	PathLocation         = "path"
	StringTypeMessage    = "Input should be a valid string"
	IntegerTypeMessage   = "Input should be a valid integer"
	unparsableBodyDetail = "Cannot parse request body"
	integerParseMessage  = "Input should be a valid integer, unable to parse string as an integer"
	notAnObjectMessage   = "Input should be a valid dictionary or object to extract fields from"
	missingMessage       = "Field required"
)

type Refusal struct {
	Status int
	Detail string
}

func (r Refusal) Error() string {
	return r.Detail
}

var ErrNotFound = Refusal{Status: http.StatusNotFound, Detail: NotFoundDetail}

func WriteFailure(writer http.ResponseWriter, request *http.Request, err error) {
	var refused Refusal
	if errors.As(err, &refused) {
		httpserver.WriteDetail(writer, refused.Status, refused.Detail)
		return
	}
	httpserver.WriteInternalError(writer, request, err)
}

type Finding struct {
	Type     string `json:"type"`
	Location []any  `json:"loc"`
	Message  string `json:"msg"`
}

type findingsBody struct {
	Detail []Finding `json:"detail"`
}

func WriteFindings(writer http.ResponseWriter, findings ...Finding) {
	httpserver.WriteJSON(writer, http.StatusUnprocessableEntity, findingsBody{Detail: findings})
}

func UnparsableInteger(location, name string) Finding {
	return Finding{Type: "int_parsing", Location: []any{location, name}, Message: integerParseMessage}
}

func PathID(writer http.ResponseWriter, request *http.Request, name string) (id int, isValid bool) {
	id, err := strconv.Atoi(request.PathValue(name))
	if err != nil {
		WriteFindings(writer, UnparsableInteger(PathLocation, name))
		return 0, false
	}
	return id, true
}

func QueryID(writer http.ResponseWriter, request *http.Request, name string) (id *int, isValid bool) {
	given := request.URL.Query().Get(name)
	if given == "" {
		return nil, true
	}
	parsed, err := strconv.Atoi(given)
	if err != nil {
		WriteFindings(writer, UnparsableInteger(QueryLocation, name))
		return nil, false
	}
	return &parsed, true
}

type Input struct {
	location []any
	findings []Finding
}

func NewInput(location ...any) *Input {
	return &Input{location: location}
}

func (i *Input) Found(findingType, message string, location ...any) {
	at := append(append([]any{}, i.location...), location...)
	i.findings = append(i.findings, Finding{Type: findingType, Location: at, Message: message})
}

func (i *Input) Missing(name string) {
	i.Found("missing", missingMessage, name)
}

func (i *Input) Refused(writer http.ResponseWriter) bool {
	if len(i.findings) == 0 {
		return false
	}
	WriteFindings(writer, i.findings...)
	return true
}

type Body struct {
	Input

	fields map[string]json.RawMessage
}

func ReadBody(writer http.ResponseWriter, request *http.Request, maxBytes int64, fieldLocation ...any) (body *Body, isValid bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxBytes))
	if err != nil || !json.Valid(raw) {
		httpserver.WriteDetail(writer, http.StatusBadRequest, unparsableBodyDetail)
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		WriteFindings(writer, Finding{Type: "model_attributes_type", Location: []any{BodyLocation, PayloadLocation}, Message: notAnObjectMessage})
		return nil, false
	}
	return &Body{Input: Input{location: fieldLocation}, fields: fields}, true
}

func IsNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

func (b *Body) Field(name string) (raw json.RawMessage, sent bool) {
	raw, sent = b.fields[name]
	return raw, sent
}

func (b *Body) Required(name string) (raw json.RawMessage, sent bool) {
	raw, sent = b.fields[name]
	if !sent {
		b.Missing(name)
	}
	return raw, sent
}

func (b *Body) Text(name string, isRequired bool) (text string, isText bool) {
	raw, sent := b.fields[name]
	if !sent {
		if isRequired {
			b.Missing(name)
		}
		return "", false
	}
	if err := json.Unmarshal(raw, &text); err != nil || IsNull(raw) {
		b.Found("string_type", StringTypeMessage, name)
		return "", false
	}
	return text, true
}

func (b *Body) BoundedText(name string, isRequired bool, minCharacters, maxCharacters int) string {
	text, isText := b.Text(name, isRequired)
	if !isText {
		return ""
	}
	b.FoundOutOfBounds(name, text, minCharacters, maxCharacters)
	return text
}

func (b *Body) FoundOutOfBounds(name, text string, minCharacters, maxCharacters int) {
	switch length := utf8.RuneCountInString(text); {
	case length < minCharacters:
		b.Found("string_too_short", fmt.Sprintf("String should have at least %d character", minCharacters), name)
	case length > maxCharacters:
		b.Found("string_too_long", fmt.Sprintf("String should have at most %d characters", maxCharacters), name)
	}
}
