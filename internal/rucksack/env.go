package rucksack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/envvars"
	"github.com/sspross/customcode-go/internal/httpserver"
)

const (
	envIDSegment    = "env_id"
	createEnvPath   = Path + "/env"
	envItemPath     = "/api/env/{" + envIDSegment + "}"
	envProjectsPath = envItemPath + "/projects"

	nameField       = "name"
	valueField      = "value"
	secretField     = "secret"
	projectIDsField = "project_ids"
	notFoundDetail  = "Not Found"
)

func envItemOut(variable envvars.Variable) api.EnvItemOut {
	return api.EnvItemOut{
		ID:         variable.ID,
		Name:       variable.Name,
		Value:      variable.ReadableValue(),
		Secret:     variable.Secret,
		ProjectIDs: variable.ProjectIDs,
	}
}

func (h handlers) envOut(ctx context.Context) ([]api.EnvItemOut, error) {
	variables, err := h.env.All(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.EnvItemOut{}
	for _, variable := range variables {
		out = append(out, envItemOut(variable))
	}
	return out, nil
}

func writeEnvFailure(writer http.ResponseWriter, request *http.Request, err error) {
	var reserved envvars.ReservedNameError
	var duplicate envvars.DuplicateNameError
	switch {
	case errors.As(err, &reserved):
		httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, reserved.Error())
	case errors.As(err, &duplicate):
		httpserver.WriteDetail(writer, http.StatusConflict, duplicate.Error())
	case errors.Is(err, envvars.ErrUnknownProject):
		httpserver.WriteDetail(writer, http.StatusUnprocessableEntity, envvars.ErrUnknownProject.Error())
	case errors.Is(err, envvars.ErrNotFound):
		httpserver.WriteDetail(writer, http.StatusNotFound, notFoundDetail)
	default:
		httpserver.WriteInternalError(writer, request, err)
	}
}

func readEnvID(writer http.ResponseWriter, request *http.Request) (int, bool) {
	id, err := strconv.Atoi(request.PathValue(envIDSegment))
	if err != nil {
		given := &input{location: pathLocation}
		given.found(envIDSegment, integerFindingType, integerFindingText)
		given.refused(writer)
		return 0, false
	}
	return id, true
}

func (b *body) flag(name string) bool {
	raw, sent := b.fields[name]
	if !sent {
		return false
	}
	var flag *bool
	if err := json.Unmarshal(raw, &flag); err != nil || flag == nil {
		b.found(name, "bool_type", "Input should be a valid boolean")
		return false
	}
	return *flag
}

func (b *body) integers(name string) []int {
	raw, sent := b.fields[name]
	if !sent {
		return nil
	}
	var numbers []*int
	if err := json.Unmarshal(raw, &numbers); err != nil || numbers == nil {
		b.found(name, "list_type", "Input should be a valid list of integers")
		return nil
	}
	integers := make([]int, 0, len(numbers))
	for _, number := range numbers {
		if number == nil {
			b.found(name, "int_type", "Input should be a valid integer")
			return nil
		}
		integers = append(integers, *number)
	}
	return integers
}

func readEnvDraft(writer http.ResponseWriter, request *http.Request) (envvars.Draft, bool) {
	sent, isReadable := readBody(writer, request)
	if !isReadable {
		return envvars.Draft{}, false
	}
	draft := envvars.Draft{Name: sent.text(nameField, true), Value: sent.text(valueField, false), Secret: sent.flag(secretField)}
	if _, hasName := sent.fields[nameField]; hasName {
		switch length := utf8.RuneCountInString(draft.Name); {
		case length < 1:
			sent.found(nameField, tooShortFindingType, "String should have at least 1 character")
		case length > envvars.MaxNameCharacters:
			sent.found(nameField, tooLongFindingType, fmt.Sprintf("String should have at most %d characters", envvars.MaxNameCharacters))
		}
	}
	if utf8.RuneCountInString(draft.Value) > envvars.MaxValueCharacters {
		sent.found(valueField, tooLongFindingType, fmt.Sprintf("String should have at most %d characters", envvars.MaxValueCharacters))
	}
	return draft, !sent.refused(writer)
}

func (h handlers) createEnvVariable(writer http.ResponseWriter, request *http.Request) {
	draft, isValid := readEnvDraft(writer, request)
	if !isValid {
		return
	}
	if err := h.env.Create(request.Context(), draft); err != nil {
		writeEnvFailure(writer, request, err)
		return
	}
	listed, err := h.rucksackOut(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, listed)
}

func (h handlers) updateEnvItem(writer http.ResponseWriter, request *http.Request) {
	id, isValid := readEnvID(writer, request)
	if !isValid {
		return
	}
	draft, isValid := readEnvDraft(writer, request)
	if !isValid {
		return
	}
	updated, err := h.env.Update(request.Context(), id, draft)
	if err != nil {
		writeEnvFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, envItemOut(updated))
}

func (h handlers) setEnvVariableProjects(writer http.ResponseWriter, request *http.Request) {
	id, isValid := readEnvID(writer, request)
	if !isValid {
		return
	}
	sent, isReadable := readBody(writer, request)
	if !isReadable {
		return
	}
	projectIDs := sent.integers(projectIDsField)
	if sent.refused(writer) {
		return
	}
	reaching, err := h.env.SetProjects(request.Context(), id, projectIDs)
	if err != nil {
		writeEnvFailure(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, envItemOut(reaching))
}

func (h handlers) deleteEnvItem(writer http.ResponseWriter, request *http.Request) {
	id, isValid := readEnvID(writer, request)
	if !isValid {
		return
	}
	if err := h.env.Delete(request.Context(), id); err != nil {
		writeEnvFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
