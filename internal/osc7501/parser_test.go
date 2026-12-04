package osc7501_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/osc7501"
)

type vector struct {
	name   string
	chunks []string
	events []osc7501.Event
}

func query() osc7501.Event {
	return osc7501.Event{Kind: osc7501.Query}
}

func root(state osc7501.State) osc7501.Event {
	return osc7501.Event{Kind: osc7501.RootReport, State: state}
}

func child(state osc7501.State) osc7501.Event {
	return osc7501.Event{Kind: osc7501.ChildReport, State: state}
}

func events(list ...osc7501.Event) []osc7501.Event {
	return list
}

func one(input string) []string {
	return []string{input}
}

func feedAll(parser *osc7501.Parser, chunks []string) []osc7501.Event {
	var got []osc7501.Event
	for _, chunk := range chunks {
		got = append(got, parser.Feed([]byte(chunk))...)
	}
	return got
}

func assertEvents(t *testing.T, got, want []osc7501.Event) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
}

func singleSequenceVectors() []vector {
	return []vector{
		{"01 query BEL", one("\x1b]7501;?\x07"), events(query())},
		{"02 query ST", one("\x1b]7501;?\x1b\\"), events(query())},
		{"03 idle", one("\x1b]7501;state=idle:app=codex\x1b\\"), events(root(osc7501.StateIdle))},
		{"04 working", one("\x1b]7501;state=working:app=codex\x1b\\"), events(root(osc7501.StateWorking))},
		{"05 blocked permission", one("\x1b]7501;state=blocked:app=codex:kind=permission\x1b\\"), events(root(osc7501.StateBlocked))},
		{"06 blocked question", one("\x1b]7501;state=blocked:app=codex:kind=question\x1b\\"), events(root(osc7501.StateBlocked))},
		{"07 done", one("\x1b]7501;state=done:app=codex\x1b\\"), events(root(osc7501.StateDone))},
		{"08 error", one("\x1b]7501;state=error:app=codex\x1b\\"), events(root(osc7501.StateError))},
		{"09 clear", one("\x1b]7501;state=clear\x1b\\"), events(root(osc7501.StateClear))},
		{"10 child blocked", one("\x1b]7501;state=blocked:app=codex:kind=permission:id=startup/trust\x1b\\"), events(child(osc7501.StateBlocked))},
		{"11 child clear", one("\x1b]7501;state=clear:id=startup/trust\x1b\\"), events(child(osc7501.StateClear))},
		{"12 idle BEL", one("\x1b]7501;state=idle:app=claude-code\x07"), events(root(osc7501.StateIdle))},
		{"13 base64 with slash", one("\x1b]7501;state=blocked:app=claude-code:kind=permission:msg=VHJ1c3QgcHJvamVjdCBmb2xkZXI/\x07"), events(root(osc7501.StateBlocked))},
		{"14 done BEL", one("\x1b]7501;state=done:app=claude-code\x07"), events(root(osc7501.StateDone))},
		{"15 kind before app", one("\x1b]7501;state=blocked:kind=auth:app=antigravity\x07"), events(root(osc7501.StateBlocked))},
		{"16 question with msg", one("\x1b]7501;state=blocked:kind=question:app=antigravity:msg=Zml4IHRlc3Rz\x07"), events(root(osc7501.StateBlocked))},
		{"17 error with msg", one("\x1b]7501;state=error:app=pi:msg=NDAxIFVzZXIgbm90IGZvdW5k\x1b\\"), events(root(osc7501.StateError))},
		{"18 unknown field title", one("\x1b]7501;state=working:app=opencode:title=Zml4IHRlc3Rz\x1b\\"), events(root(osc7501.StateWorking))},
		{"19 child with title", one("\x1b]7501;state=working:app=opencode:id=ses_01:title=Zml4IHRlc3Rz\x1b\\"), events(child(osc7501.StateWorking))},
		{"20 child end", one("\x1b]7501;state=clear:id=ses_01\x1b\\"), events(child(osc7501.StateClear))},
		{"21 state last", one("\x1b]7501;app=x:kind=permission:state=blocked\x07"), events(root(osc7501.StateBlocked))},
		{"22 value containing equals", one("\x1b]7501;state=idle:app=x:future=1:other=a=b\x07"), events(root(osc7501.StateIdle))},
		{"23 base64 padding", one("\x1b]7501;state=idle:msg=YQ==\x07"), events(root(osc7501.StateIdle))},
	}
}

func runVectors(t *testing.T, vectors []vector) {
	t.Helper()
	for _, v := range vectors {
		t.Run(v.name, func(t *testing.T) {
			assertEvents(t, feedAll(&osc7501.Parser{}, v.chunks), v.events)
		})
	}
}

func TestSingleSequences(t *testing.T) {
	runVectors(t, singleSequenceVectors())
}

func TestReplyIsTheQueryInItsSTForm(t *testing.T) {
	if osc7501.Reply != "\x1b]7501;?\x1b\\" {
		t.Fatalf("Reply = %q", osc7501.Reply)
	}
}
