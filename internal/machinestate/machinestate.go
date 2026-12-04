package machinestate

import (
	"strings"

	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/wire"
)

type State struct {
	Hash  *string
	Error *string
}

type States map[string]State

type Verdict string

const (
	Current Verdict = "current"
	Failed  Verdict = "failed"
	Pending Verdict = "pending"
	Unknown Verdict = "unknown"
)

type FitnessVerdict string

const (
	Fit    FitnessVerdict = "fit"
	NotYet FitnessVerdict = "not_yet"
	Unfit  FitnessVerdict = "unfit"
)

const (
	notYetRefusal = "This Machine has not reported an applied Config Dir yet. The reconcile runs when its Outpost connects; " +
		"if its Outpost row reads outdated, press Upgrade."
	unfitRefusalStart = "This Machine's Config Dir did not land."
)

type ApplyFailure struct {
	Harness harness.Harness
	Error   string
}

type Fitness struct {
	Verdict  FitnessVerdict
	Failures []ApplyFailure
}

func Parse(reported wire.ConfigStates) States {
	states := States{}
	for _, each := range harness.All() {
		if state, named := reported[each.Key]; named {
			states[each.Key] = State(state)
		}
	}
	return states
}

func (states States) Verdict(of harness.Harness) Verdict {
	state, reported := states[of.Key]
	switch {
	case !reported:
		return Unknown
	case state.Error != nil:
		return Failed
	case state.Hash != nil && *state.Hash != "":
		return Current
	default:
		return Pending
	}
}

func (states States) HasApplied(of harness.Harness) bool {
	return states.Verdict(of) == Current
}

func (states States) Applied() []harness.Harness {
	var applied []harness.Harness
	for _, each := range harness.All() {
		if states.HasApplied(each) {
			applied = append(applied, each)
		}
	}
	return applied
}

func (states States) NeedsSync(of harness.Harness, serverHash string) bool {
	reported := states[of.Key].Hash
	return reported == nil || *reported != serverHash
}

func (states States) Fitness() Fitness {
	var failures []ApplyFailure
	anyPending := false
	for _, each := range harness.All() {
		switch states.Verdict(each) {
		case Failed:
			failures = append(failures, ApplyFailure{Harness: each, Error: *states[each.Key].Error})
		case Pending:
			anyPending = true
		case Current, Unknown:
		}
	}
	switch {
	case len(failures) > 0:
		return Fitness{Verdict: Unfit, Failures: failures}
	case anyPending:
		return Fitness{Verdict: NotYet}
	default:
		return Fitness{Verdict: Fit}
	}
}

func (fitness Fitness) Fit() bool {
	return fitness.Verdict == Fit
}

func (fitness Fitness) Refusal() string {
	switch fitness.Verdict {
	case Fit:
		return ""
	case NotYet:
		return notYetRefusal
	case Unfit:
	}
	sentence := []string{unfitRefusalStart}
	for _, failure := range fitness.Failures {
		sentence = append(sentence, failure.Harness.Label+": "+failure.Error)
	}
	return strings.Join(sentence, " ")
}
