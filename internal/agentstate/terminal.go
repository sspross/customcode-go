package agentstate

import "github.com/sspross/customcode-go/internal/osc7501"

type Shown string

const (
	None    Shown = "none"
	Idle    Shown = "idle"
	Working Shown = "working"
	Blocked Shown = "blocked"
)

type Terminal struct {
	reported Shown
}

func (t *Terminal) Shown() Shown {
	if t.reported == "" {
		return None
	}
	return t.reported
}

func (t *Terminal) Apply(event osc7501.Event) (Shown, bool) {
	if event.Kind != osc7501.RootReport {
		return t.Shown(), false
	}
	shown, known := shownFor(event.State)
	if !known {
		return t.Shown(), false
	}
	return t.show(shown)
}

func (t *Terminal) ReporterEnded() (Shown, bool) {
	return t.show(None)
}

func (t *Terminal) show(shown Shown) (Shown, bool) {
	changed := shown != t.Shown()
	t.reported = shown
	return shown, changed
}

func shownFor(state osc7501.State) (Shown, bool) {
	switch state {
	case osc7501.StateWorking:
		return Working, true
	case osc7501.StateBlocked:
		return Blocked, true
	case osc7501.StateIdle, osc7501.StateDone, osc7501.StateError:
		return Idle, true
	case osc7501.StateClear:
		return None, true
	}
	return None, false
}
