package rucksack

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/configpath"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	maxBodyBytes = 8 << 20
	pathField    = "path"
	sectionField = "section"
	textField    = "text"
	unitField    = "unit"
)

func foundUnknownSection(given *restrequest.Input, name string) {
	if !configstore.IsSection(name) {
		given.Found("literal_error", fmt.Sprintf("'%s' is not a section of the Config Dir", name), sectionField)
	}
}

type entryQuery struct {
	path    string
	section string
}

func readEntryQuery(writer http.ResponseWriter, request *http.Request) (entryQuery, bool) {
	query := request.URL.Query()
	given := restrequest.NewInput(restrequest.QueryLocation)
	for _, name := range []string{pathField, sectionField} {
		if !query.Has(name) {
			given.Found("missing", "Field required", name)
		}
	}
	if query.Has(sectionField) {
		foundUnknownSection(given, query.Get(sectionField))
	}
	if given.Refused(writer) {
		return entryQuery{}, false
	}
	return entryQuery{path: query.Get(pathField), section: query.Get(sectionField)}, true
}

type body struct {
	*restrequest.Body
}

func readBody(writer http.ResponseWriter, request *http.Request) (*body, bool) {
	read, isValid := restrequest.ReadBody(writer, request, maxBodyBytes, restrequest.BodyLocation)
	if !isValid {
		return nil, false
	}
	return &body{Body: read}, true
}

func (b *body) text(name string, isRequired bool) string {
	text, _ := b.Text(name, isRequired)
	return text
}

func (b *body) storePath() string {
	path := b.text(pathField, true)
	if _, sent := b.Field(pathField); !sent {
		return ""
	}
	switch length := utf8.RuneCountInString(path); {
	case length < 1:
		b.Found("string_too_short", "String should have at least 1 character", pathField)
	case length > configpath.MaxPathLength:
		b.Found("string_too_long", fmt.Sprintf("String should have at most %d characters", configpath.MaxPathLength), pathField)
	}
	return path
}

func (b *body) sectionName() string {
	name := b.text(sectionField, true)
	if _, sent := b.Field(sectionField); sent {
		foundUnknownSection(&b.Input, name)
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
	if given.Refused(writer) {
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
	if given.Refused(writer) {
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
	if _, sent := given.Field(unitField); sent && unit != configstore.UnitFile && unit != configstore.UnitSkill {
		given.Found("literal_error", fmt.Sprintf("Input should be '%s' or '%s'", configstore.UnitFile, configstore.UnitSkill), unitField)
	}
	if given.Refused(writer) {
		return
	}
	overridden, err := h.config.Override(request.Context(), path, unit, section)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, api.ConfigDirEntryOut{Path: overridden.Path, Section: overridden.Section})
}
