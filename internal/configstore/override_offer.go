package configstore

import (
	"context"
	"fmt"

	"github.com/sspross/customcode-go/internal/harness"
)

type OverrideOfferKind string

type OverrideUnit string

const (
	OverrideAvailable OverrideOfferKind = "available"
	OverrideElsewhere OverrideOfferKind = "elsewhere"
	OverrideRefused   OverrideOfferKind = "refused"
	OverrideNone      OverrideOfferKind = "none"

	UnitFile  OverrideUnit = "file"
	UnitSkill OverrideUnit = "skill"

	wholeSkillOffer = "A skill is overridden whole, never file by file, so this file has no override " +
		"of its own. Override %s on its own row to copy the whole skill into a Harness section."
)

type OverrideOffer struct {
	Kind   OverrideOfferKind
	Unit   OverrideUnit
	Path   string
	Reason string
}

func OfferOverride(path, section string, imported ImportedSkills) OverrideOffer {
	if section != harness.SharedSection {
		return OverrideOffer{Kind: OverrideNone}
	}
	if directory, inSkill := skillDirectoryOfFile(path); inSkill {
		if owned, found := skillOwnership(directory, imported); found {
			return OverrideOffer{Kind: OverrideRefused, Path: directory, Reason: owned.shadowReason}
		}
		return OverrideOffer{
			Kind:   OverrideElsewhere,
			Unit:   UnitSkill,
			Path:   directory,
			Reason: fmt.Sprintf(wholeSkillOffer, directory),
		}
	}
	if owned, found := ownershipOf(path, imported); found {
		return OverrideOffer{Kind: OverrideRefused, Path: path, Reason: owned.shadowReason}
	}
	return OverrideOffer{Kind: OverrideAvailable, Unit: UnitFile, Path: path}
}

func (s *Store) OfferOverride(ctx context.Context, path, section string) (OverrideOffer, error) {
	imported, err := importedSkills(ctx, s.db)
	if err != nil {
		return OverrideOffer{}, err
	}
	return OfferOverride(path, section, imported), nil
}
