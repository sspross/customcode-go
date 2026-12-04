package rucksack

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	maxBodyBytes         = 8 << 20
	unparsableBodyDetail = "Cannot parse request body"
	pathField            = "path"
	sectionField         = "section"
	textField            = "text"
	unitField            = "unit"
	queryLocation        = "query"
	bodyLocation         = "body"
)

type validationFinding struct {
	Type     string   `json:"type"`
	Location []string `json:"loc"`
	Message  string   `json:"msg"`
}

type validationBody struct {
	Detail []validationFinding `json:"detail"`
}

type input struct {
	location string
	findings []validationFinding
}

func (i *input) found(name, findingType, message string) {
	i.findings = append(i.findings, validationFinding{Type: findingType, Location: []string{i.location, name}, Message: message})
}

func (i *input) refused(writer http.ResponseWriter) bool {
	if len(i.findings) == 0 {
		return false
	}
	httpserver.WriteJSON(writer, http.StatusUnprocessableEntity, validationBody{Detail: i.findings})
	return true
}

func (i *input) section(name string) {
	if !configstore.IsSection(name) {
		i.found(sectionField, "literal_error", fmt.Sprintf("'%s' is not a section of the Config Dir", name))
	}
}

type entryQuery struct {
	path    string
	section string
}

func readEntryQuery(writer http.ResponseWriter, request *http.Request) (entryQuery, bool) {
	query := request.URL.Query()
	given := &input{location: queryLocation}
	for _, name := range []string{pathField, sectionField} {
		if !query.Has(name) {
			given.found(name, "missing", "Field required")
		}
	}
	if query.Has(sectionField) {
		given.section(query.Get(sectionField))
	}
	if given.refused(writer) {
		return entryQuery{}, false
	}
	return entryQuery{path: query.Get(pathField), section: query.Get(sectionField)}, true
}

type body struct {
	input
	fields map[string]json.RawMessage
}

func readBody(writer http.ResponseWriter, request *http.Request) (*body, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxBodyBytes))
	if err != nil || !json.Valid(raw) {
		httpserver.WriteDetail(writer, http.StatusBadRequest, unparsableBodyDetail)
		return nil, false
	}
	read := &body{input: input{location: bodyLocation}}
	if err := json.Unmarshal(raw, &read.fields); err != nil || read.fields == nil {
		read.found("payload", "model_attributes_type", "Input should be a valid dictionary or object to extract fields from")
		read.refused(writer)
		return nil, false
	}
	return read, true
}

func (b *body) text(name string, isRequired bool) string {
	raw, sent := b.fields[name]
	if !sent {
		if isRequired {
			b.found(name, "missing", "Field required")
		}
		return ""
	}
	var text *string
	if err := json.Unmarshal(raw, &text); err != nil || text == nil {
		b.found(name, "string_type", "Input should be a valid string")
		return ""
	}
	return *text
}

func (b *body) storePath() string {
	path := b.text(pathField, true)
	if _, sent := b.fields[pathField]; !sent {
		return ""
	}
	switch length := utf8.RuneCountInString(path); {
	case length < 1:
		b.found(pathField, "string_too_short", "String should have at least 1 character")
	case length > configpath.MaxPathLength:
		b.found(pathField, "string_too_long",
			fmt.Sprintf("String should have at most %d characters", configpath.MaxPathLength))
	}
	return path
}

func (b *body) sectionName() string {
	name := b.text(sectionField, true)
	if _, sent := b.fields[sectionField]; sent {
		b.section(name)
	}
	return name
}

func writeFailure(writer http.ResponseWriter, request *http.Request, err error) {
	var refused *configstore.Refused
	if errors.As(err, &refused) {
		httpserver.WriteDetail(writer, refused.Status, refused.Sentence)
		return
	}
	httpserver.WriteInternalError(writer, request, err)
}

func (h handlers) writeFile(writer http.ResponseWriter, request *http.Request, status int, path, section string) {
	file, found, err := h.config.File(request.Context(), path, section)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	if !found {
		httpserver.WriteDetail(writer, http.StatusNotFound, configstore.NoSuchFileSentence)
		return
	}
	reason, err := h.config.ReadOnlyReason(request.Context(), path, section)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, status, api.ConfigDirFileContentOut{
		Path:           file.Path,
		Section:        file.Section,
		SizeBytes:      len(file.Content),
		Text:           file.Content,
		ReadOnly:       reason != "",
		ReadOnlyReason: absentWhenEmpty(reason),
	})
}

func (h handlers) readFile(writer http.ResponseWriter, request *http.Request) {
	entry, isValid := readEntryQuery(writer, request)
	if !isValid {
		return
	}
	h.writeFile(writer, request, http.StatusOK, entry.path, entry.section)
}

func (h handlers) saveFile(writer http.ResponseWriter, request *http.Request) {
	entry, isValid := readEntryQuery(writer, request)
	if !isValid {
		return
	}
	given, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	text := given.text(textField, true)
	if given.refused(writer) {
		return
	}
	if err := h.config.Save(request.Context(), entry.path, text, entry.section); err != nil {
		writeFailure(writer, request, err)
		return
	}
	h.writeFile(writer, request, http.StatusOK, entry.path, entry.section)
}

func (h handlers) createFile(writer http.ResponseWriter, request *http.Request) {
	given, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	path := strings.TrimSpace(given.storePath())
	section := given.sectionName()
	text := given.text(textField, false)
	if given.refused(writer) {
		return
	}
	if err := h.config.Create(request.Context(), path, text, section); err != nil {
		writeFailure(writer, request, err)
		return
	}
	h.writeFile(writer, request, http.StatusCreated, path, section)
}

func (h handlers) deleteFile(writer http.ResponseWriter, request *http.Request) {
	entry, isValid := readEntryQuery(writer, request)
	if !isValid {
		return
	}
	if err := h.config.Delete(request.Context(), entry.path, entry.section); err != nil {
		writeFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h handlers) deleteDirectory(writer http.ResponseWriter, request *http.Request) {
	entry, isValid := readEntryQuery(writer, request)
	if !isValid {
		return
	}
	if err := h.config.DeleteDirectory(request.Context(), entry.path, entry.section); err != nil {
		writeFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (h handlers) override(writer http.ResponseWriter, request *http.Request) {
	given, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	path := given.storePath()
	section := given.sectionName()
	unit := configstore.OverrideUnit(given.text(unitField, true))
	if _, sent := given.fields[unitField]; sent && unit != configstore.UnitFile && unit != configstore.UnitSkill {
		given.found(unitField, "literal_error",
			fmt.Sprintf("Input should be '%s' or '%s'", configstore.UnitFile, configstore.UnitSkill))
	}
	if given.refused(writer) {
		return
	}
	overridden, err := h.config.Override(request.Context(), path, unit, section)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, api.ConfigDirEntryOut{Path: overridden.Path, Section: overridden.Section})
}
