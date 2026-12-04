package workspace

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const (
	maxBodyBytes          = 1 << 20
	notFoundDetail        = "Not Found"
	unparsableBodyDetail  = "Cannot parse request body"
	colorPattern          = `^(#[0-9a-fA-F]{6})?$`
	maxNameCharacters     = 200
	maxRemoteDirCharacter = 1024
)

var colorExpression = regexp.MustCompile(colorPattern)

type handlers struct {
	store *store.Store
	url   string
	hub   *outposthub.Hub

	outpostEndpoints []string

	terminals *terminal.Registry
	tokens    *terminaltoken.Index
}

type refusal struct {
	status int
	detail string
}

func (r refusal) Error() string {
	return r.detail
}

var errNotFound = refusal{status: http.StatusNotFound, detail: notFoundDetail}

type validationFinding struct {
	Type     string   `json:"type"`
	Location []string `json:"loc"`
	Message  string   `json:"msg"`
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

func pathID(writer http.ResponseWriter, request *http.Request, name string) (id int, isValid bool) {
	id, err := strconv.Atoi(request.PathValue(name))
	if err != nil {
		writeFindings(writer, []validationFinding{{
			Type:     "int_parsing",
			Location: []string{"path", name},
			Message:  "Input should be a valid integer, unable to parse string as an integer",
		}})
		return 0, false
	}
	return id, true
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
			Location: []string{"body", "payload"},
			Message:  "Input should be a valid dictionary or object to extract fields from",
		}})
		return nil, false
	}
	return &bodyFields{fields: fields}, true
}

func (b *bodyFields) found(name, findingType, message string) {
	b.findings = append(b.findings, validationFinding{Type: findingType, Location: []string{"body", "payload", name}, Message: message})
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

func (b *bodyFields) required(name string) (json.RawMessage, bool) {
	raw, sent := b.fields[name]
	if !sent {
		b.found(name, "missing", "Field required")
	}
	return raw, sent
}

func (b *bodyFields) requiredText(name string, maxCharacters int) string {
	raw, sent := b.required(name)
	if !sent {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || isNull(raw) {
		b.found(name, "string_type", "Input should be a valid string")
		return ""
	}
	switch length := utf8.RuneCountInString(text); {
	case length < 1:
		b.found(name, "string_too_short", "String should have at least 1 character")
	case length > maxCharacters:
		b.found(name, "string_too_long", fmt.Sprintf("String should have at most %d characters", maxCharacters))
	}
	return text
}

func (b *bodyFields) color() (color string, sent bool) {
	const name = "color"
	raw, sent := b.fields[name]
	if !sent {
		return "", false
	}
	if err := json.Unmarshal(raw, &color); err != nil || isNull(raw) {
		b.found(name, "string_type", "Input should be a valid string")
		return "", true
	}
	if !colorExpression.MatchString(color) {
		b.found(name, "string_pattern_mismatch", "String should match pattern '"+colorPattern+"'")
	}
	return color, true
}

func (b *bodyFields) pinned() (pinned, sent bool) {
	const name = "pinned"
	raw, sent := b.fields[name]
	if !sent {
		return false, false
	}
	if err := json.Unmarshal(raw, &pinned); err != nil || isNull(raw) {
		b.found(name, "bool_type", "Input should be a valid boolean")
	}
	return pinned, true
}

func (b *bodyFields) machineID() (machineID *int, sent bool) {
	const name = "machine_id"
	raw, sent := b.fields[name]
	if !sent || isNull(raw) {
		return nil, sent
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		b.found(name, "int_type", "Input should be a valid integer")
		return nil, true
	}
	return &id, true
}

func (h handlers) inTransaction(ctx context.Context, work func(transaction *sql.Tx) error) error {
	transaction, err := h.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := work(transaction); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
