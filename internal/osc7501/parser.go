package osc7501

import "bytes"

const (
	Reply            = "\x1b]7501;?\x1b\\"
	MaxSequenceBytes = 4096
)

type State string

const (
	StateIdle    State = "idle"
	StateWorking State = "working"
	StateBlocked State = "blocked"
	StateDone    State = "done"
	StateError   State = "error"
	StateClear   State = "clear"
)

type EventKind int

const (
	Query EventKind = iota + 1
	RootReport
	ChildReport
)

type Event struct {
	Kind  EventKind
	State State
}

type phase int

const (
	phaseGround phase = iota
	phaseEscape
	phaseSequence
	phaseSequenceEscape
)

const (
	escapeByte          = 0x1b
	bellByte            = 0x07
	introducerFinalByte = ']'
	terminatorFinalByte = '\\'
	sequencePrefix      = "7501;"
	queryBody           = "?"
)

type Parser struct {
	phase    phase
	sequence []byte
}

func (p *Parser) Feed(chunk []byte) []Event {
	var events []Event
	for _, b := range chunk {
		if event, ok := p.step(b); ok {
			events = append(events, event)
		}
	}
	return events
}

func (p *Parser) BufferedBytes() int {
	return len(p.sequence)
}

func (p *Parser) step(b byte) (Event, bool) {
	switch p.phase {
	case phaseGround:
		if b == escapeByte {
			p.phase = phaseEscape
		}
	case phaseEscape:
		p.afterEscape(b)
	case phaseSequence:
		switch b {
		case bellByte:
			return p.finish()
		case escapeByte:
			p.phase = phaseSequenceEscape
		default:
			p.collect(b)
		}
	case phaseSequenceEscape:
		if b == terminatorFinalByte {
			return p.finish()
		}
		p.afterEscape(b)
	}
	return Event{}, false
}

func (p *Parser) afterEscape(b byte) {
	p.sequence = p.sequence[:0]
	switch b {
	case introducerFinalByte:
		p.phase = phaseSequence
	case escapeByte:
		p.phase = phaseEscape
	default:
		p.phase = phaseGround
	}
}

func (p *Parser) collect(b byte) {
	position := len(p.sequence)
	prefixMismatch := position < len(sequencePrefix) && b != sequencePrefix[position]
	if prefixMismatch || position >= MaxSequenceBytes {
		p.abandon()
		return
	}
	p.sequence = append(p.sequence, b)
}

func (p *Parser) abandon() {
	p.sequence = p.sequence[:0]
	p.phase = phaseGround
}

func (p *Parser) finish() (Event, bool) {
	sequence := p.sequence
	p.abandon()
	if len(sequence) < len(sequencePrefix) {
		return Event{}, false
	}
	return parseBody(sequence[len(sequencePrefix):])
}

func parseBody(body []byte) (Event, bool) {
	if string(body) == queryBody {
		return Event{Kind: Query}, true
	}
	var state State
	kind := RootReport
	for _, pair := range bytes.Split(body, []byte{':'}) {
		key, value, hasValue := bytes.Cut(pair, []byte{'='})
		if !hasValue {
			continue
		}
		switch string(key) {
		case "state":
			state = State(value)
		case "id":
			kind = ChildReport
		}
	}
	if !knownState(state) {
		return Event{}, false
	}
	return Event{Kind: kind, State: state}, true
}

func knownState(state State) bool {
	switch state {
	case StateIdle, StateWorking, StateBlocked, StateDone, StateError, StateClear:
		return true
	}
	return false
}
