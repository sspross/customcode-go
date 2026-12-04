package rucksack

import (
	"context"
	"net/http"
	"slices"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/configpayload"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/httpserver"
)

type handlers struct {
	config *configstore.Store
}

func absentWhenEmpty(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func fileOut(entry configpayload.Entry, imported configstore.ImportedSkills) api.ConfigDirFileOut {
	reason := configstore.ReadOnlyReason(entry.Path, entry.Section, imported)
	offer := configstore.OfferOverride(entry.Path, entry.Section, imported)
	return api.ConfigDirFileOut{
		Path:           entry.Path,
		Section:        entry.Section,
		SizeBytes:      entry.SizeBytes,
		ReadOnly:       reason != "",
		ReadOnlyReason: absentWhenEmpty(reason),
		DeployOwned:    configstore.IsDeployOwned(entry.Path),
		Override: api.ConfigDirOverrideOut{
			Kind:   string(offer.Kind),
			Unit:   absentWhenEmpty(string(offer.Unit)),
			Path:   absentWhenEmpty(offer.Path),
			Reason: absentWhenEmpty(offer.Reason),
		},
	}
}

func machineLocalOut() api.MachineLocalPathsOut {
	return api.MachineLocalPathsOut{
		Filenames:         slices.Sorted(slices.Values(harness.MachineLocalFilenames())),
		RootFilenames:     slices.Sorted(slices.Values(harness.MachineLocalRootFilenames())),
		FilenameSuffixes:  slices.Clone(harness.MachineLocalSuffixes()),
		DirectoryPrefixes: slices.Clone(harness.MachineLocalDirPrefixes()),
	}
}

func (h handlers) configDirOut(ctx context.Context) (api.ConfigDirOut, error) {
	files, err := h.config.Files(ctx)
	if err != nil {
		return api.ConfigDirOut{}, err
	}
	imported, err := h.config.ImportedSkills(ctx)
	if err != nil {
		return api.ConfigDirOut{}, err
	}
	out := api.ConfigDirOut{
		Files:          []api.ConfigDirFileOut{},
		Resolved:       map[string][]api.ResolvedConfigDirFileOut{},
		MachineLocal:   machineLocalOut(),
		HarnessTargets: map[string]string{},
	}
	for _, entry := range configpayload.Stored(files) {
		out.Files = append(out.Files, fileOut(entry, imported))
	}
	for _, owner := range harness.All() {
		resolved := []api.ResolvedConfigDirFileOut{}
		for _, entry := range configpayload.Resolve(files, owner).Entries() {
			resolved = append(resolved, api.ResolvedConfigDirFileOut{Path: entry.Path, Section: entry.Section})
		}
		out.Resolved[owner.Key] = resolved
		out.HarnessTargets[owner.Key] = owner.ConfigDirTargetTilde
	}
	return out, nil
}

func (h handlers) list(writer http.ResponseWriter, request *http.Request) {
	configDir, err := h.configDirOut(request.Context())
	if err != nil {
		httpserver.WriteInternalError(writer, request, err)
		return
	}
	httpserver.WriteJSON(writer, http.StatusOK, api.RucksackOut{
		ConfigDir:    configDir,
		Env:          []api.EnvItemOut{},
		SkillSources: []api.SkillSourceOut{},
	})
}
