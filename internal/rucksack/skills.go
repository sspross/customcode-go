package rucksack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/sspross/customcode-go/internal/restrequest"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/httpserver"
	"github.com/sspross/customcode-go/internal/skillimport"
)

const (
	ownerRepoField      = "owner_repo"
	refField            = "ref"
	forSourceIDField    = "for_source_id"
	skillNamesField     = "skill_names"
	maxRepoFieldLength  = 200
	integerFindingType  = "int_parsing"
	integerFindingText  = "Input should be a valid integer, unable to parse string as an integer"
	decimalBase         = 10
	sourceIDBits        = 64
	noAskingSource      = 0
	tooLongFindingType  = "string_too_long"
	tooShortFindingType = "string_too_short"
)

func (b *body) boundedText(name string, isRequired bool, minLength int) string {
	text := b.text(name, isRequired)
	if _, sent := b.Field(name); !sent {
		return text
	}
	switch length := utf8.RuneCountInString(text); {
	case length < minLength:
		b.Found(tooShortFindingType, fmt.Sprintf("String should have at least %d character", minLength), name)
	case length > maxRepoFieldLength:
		b.Found(tooLongFindingType, fmt.Sprintf("String should have at most %d characters", maxRepoFieldLength), name)
	}
	return text
}

func (b *body) skillNames() []string {
	raw, sent := b.Field(skillNamesField)
	if !sent {
		b.Found("missing", "Field required", skillNamesField)
		return nil
	}
	var names []*string
	if err := json.Unmarshal(raw, &names); err != nil || names == nil {
		b.Found("list_type", "Input should be a valid list", skillNamesField)
		return nil
	}
	if len(names) == 0 {
		b.Found("too_short", "List should have at least 1 item after validation, not 0", skillNamesField)
		return nil
	}
	texts := make([]string, 0, len(names))
	for _, name := range names {
		if name == nil {
			b.Found("string_type", "Input should be a valid string", skillNamesField)
			return nil
		}
		texts = append(texts, *name)
	}
	return texts
}

func parsedSourceID(text string) (int64, bool) {
	id, err := strconv.ParseInt(text, decimalBase, sourceIDBits)
	return id, err == nil
}

func readSourceID(writer http.ResponseWriter, request *http.Request) (int64, bool) {
	id, isInteger := parsedSourceID(request.PathValue(sourceIDSegment))
	if !isInteger {
		given := restrequest.NewInput(restrequest.PathLocation)
		given.Found(integerFindingType, integerFindingText, sourceIDSegment)
		given.Refused(writer)
		return 0, false
	}
	return id, true
}

type offerQuery struct {
	ownerRepo      string
	ref            string
	askingSourceID int64
}

func readOfferQuery(writer http.ResponseWriter, request *http.Request) (offerQuery, bool) {
	query := request.URL.Query()
	given := restrequest.NewInput(restrequest.QueryLocation)
	asked := offerQuery{ownerRepo: query.Get(ownerRepoField), ref: query.Get(refField), askingSourceID: noAskingSource}
	if !query.Has(ownerRepoField) {
		given.Found("missing", "Field required", ownerRepoField)
	}
	if query.Has(forSourceIDField) {
		id, isInteger := parsedSourceID(query.Get(forSourceIDField))
		if !isInteger {
			given.Found(integerFindingType, integerFindingText, forSourceIDField)
		}
		asked.askingSourceID = id
	}
	return asked, !given.Refused(writer)
}

func (h handlers) skillSourcesOut(ctx context.Context) ([]api.SkillSourceOut, error) {
	out := []api.SkillSourceOut{}
	sources, err := h.config.SkillSources(ctx)
	if err != nil || len(sources) == 0 {
		return out, err
	}
	rows, err := h.config.SkillRows(ctx)
	if err != nil {
		return nil, err
	}
	for _, source := range sources {
		skills := []api.SourceSkillOut{}
		for _, pick := range skillimport.PickStates(source, rows) {
			skills = append(skills, api.SourceSkillOut{Name: pick.Name, Directory: pick.Directory, State: pick.State})
		}
		out = append(out, api.SkillSourceOut{
			ID:          int(source.ID),
			OwnerRepo:   source.OwnerRepo,
			TrackedRef:  source.TrackedRef,
			ImportedSha: source.ImportedSHA,
			ImportedAt:  source.ImportedAt,
			Skills:      skills,
		})
	}
	return out, nil
}

func (h handlers) fetchArchive(ctx context.Context, ownerRepoText, refText string) (skillimport.Archive, error) {
	ownerRepo, err := skillimport.ParseOwnerRepo(ownerRepoText)
	if err != nil {
		return skillimport.Archive{}, err
	}
	ref, err := skillimport.ParseRef(refText)
	if err != nil {
		return skillimport.Archive{}, err
	}
	return h.skills.Fetch(ctx, ownerRepo, ref)
}

func offeredSkillOut(skill skillimport.OfferedSkill, availability skillimport.Availability) api.OfferedSkillOut {
	out := api.OfferedSkillOut{
		Name:              skill.Name,
		Path:              skill.Path,
		Description:       skill.Description,
		Directory:         availability.Directory,
		NameUsable:        availability.NameUsable,
		UnavailableReason: absentWhenEmpty(availability.Reason),
	}
	if availability.Holder != nil {
		out.TakenBy = &api.SkillHolderOut{Kind: availability.Holder.Kind, OwnerRepo: availability.Holder.OwnerRepo}
	}
	return out
}

func (h handlers) offeredSkills(writer http.ResponseWriter, request *http.Request) {
	asked, isValid := readOfferQuery(writer, request)
	if !isValid {
		return
	}
	archive, err := h.fetchArchive(request.Context(), asked.ownerRepo, asked.ref)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	rows, err := h.config.SkillRows(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	offered := archive.OfferedSkills()
	names := make([]string, 0, len(offered))
	for _, skill := range offered {
		names = append(names, skill.Name)
	}
	availabilities := skillimport.Availabilities(names, rows, asked.askingSourceID)
	out := api.SkillOfferOut{
		OwnerRepo:   archive.OwnerRepo,
		Ref:         archive.Ref,
		ResolvedSha: archive.ResolvedSHA,
		Skills:      []api.OfferedSkillOut{},
	}
	for _, skill := range offered {
		out.Skills = append(out.Skills, offeredSkillOut(skill, availabilities[skill.Name]))
	}
	httpserver.WriteJSON(writer, http.StatusOK, out)
}

func (h handlers) importSkills(writer http.ResponseWriter, request *http.Request) {
	given, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	ownerRepo := given.boundedText(ownerRepoField, true, 1)
	ref := given.boundedText(refField, false, 0)
	skillNames := given.skillNames()
	if given.Refused(writer) {
		return
	}
	archive, err := h.fetchArchive(request.Context(), ownerRepo, ref)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	plan, err := archive.PlanImport(skillNames)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	if err := h.config.ImportSkills(request.Context(), plan); err != nil {
		writeFailure(writer, request, err)
		return
	}
	listed, err := h.rucksackOut(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusCreated, listed)
}

func (h handlers) updateSkillSource(writer http.ResponseWriter, request *http.Request) {
	sourceID, isValid := readSourceID(writer, request)
	if !isValid {
		return
	}
	given, isValid := readBody(writer, request)
	if !isValid {
		return
	}
	skillNames := given.skillNames()
	if given.Refused(writer) {
		return
	}
	source, found, err := h.config.SkillSource(request.Context(), sourceID)
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	if !found {
		httpserver.WriteDetail(writer, http.StatusNotFound, configstore.NoSuchSkillSourceSentence)
		return
	}
	archive, err := h.fetchArchive(request.Context(), source.OwnerRepo, source.TrackedRef)
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	var plan skillimport.UpdatePlan
	report, err := h.config.MirrorSkillSource(request.Context(), sourceID,
		func(recorded configstore.SkillSource) (configstore.SkillMirror, error) {
			var err error
			plan, err = archive.PlanUpdate(recorded.PickedSkillNames, skillNames)
			return plan.Mirror, err
		})
	if err != nil {
		writeFailure(writer, request, err)
		return
	}
	listed, err := h.rucksackOut(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, api.SkillUpdateOut{
		FilesAdded:     report.FilesAdded,
		FilesUpdated:   report.FilesUpdated,
		FilesRemoved:   report.FilesRemoved,
		SkillsAdded:    plan.SkillsAdded,
		SkillsUnticked: plan.SkillsUnticked,
		SkillsRemoved:  plan.SkillsRemoved,
		ImportedSha:    report.ImportedSHA,
		Rucksack:       listed,
	})
}

func (h handlers) removeSkillSource(writer http.ResponseWriter, request *http.Request) {
	sourceID, isValid := readSourceID(writer, request)
	if !isValid {
		return
	}
	if err := h.config.RemoveSkillSource(request.Context(), sourceID); err != nil {
		writeFailure(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
