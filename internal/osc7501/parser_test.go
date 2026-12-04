package osc7501_test

import (
	"reflect"
	"strings"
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

func silentVectors() []vector {
	return []vector{
		{"30 plain output", one("hello\r\n"), nil},
		{"31 OSC 0", one("\x1b]0;my title\x07"), nil},
		{"32 OSC 133", one("\x1b]133;A\x1b\\"), nil},
		{"33 longer number", one("\x1b]75010;state=idle\x07"), nil},
		{"34 shorter number", one("\x1b]750;state=idle\x07"), nil},
		{"35 unknown state", one("\x1b]7501;state=flying:app=x\x07"), nil},
		{"36 no state", one("\x1b]7501;app=x\x07"), nil},
		{"37 empty body", one("\x1b]7501;\x07"), nil},
		{"38 unterminated", one("\x1b]7501;state=working"), nil},
		{"39 OSC 21337", one("\x1b]21337;status=working;indicator=;status-color=;detail=\x07"), nil},
		{"40 CSI", one("\x1b[2J\x1b[H"), nil},
		{"41 no ESC", one("]7501;state=idle\x07"), nil},
	}
}

func surroundedVectors() []vector {
	return []vector{
		{"50 surrounding text", one("abc\x1b]7501;state=working:app=codex\x1b\\def"), events(root(osc7501.StateWorking))},
		{"51 two reports", one("\x1b]7501;state=idle:app=x\x07\x1b]7501;state=working:app=x\x07"), events(root(osc7501.StateIdle), root(osc7501.StateWorking))},
		{"52 two queries", one("\x1b]7501;?\x07\x1b]7501;?\x07"), events(query(), query())},
		{"53 root then child", one("\x1b]7501;state=working:app=opencode\x1b\\\x1b]7501;state=working:app=opencode:id=ses_01\x1b\\"), events(root(osc7501.StateWorking), child(osc7501.StateWorking))},
		{"54 between other sequences", one("\x1b]0;t\x07\x1b]7501;state=idle:app=x\x07\x1b[0m"), events(root(osc7501.StateIdle))},
		{"55 aborted by a new ESC", one("\x1b]7501;state=wor\x1b]7501;state=idle:app=x\x07"), events(root(osc7501.StateIdle))},
	}
}

func chunkedVectors() []vector {
	return []vector{
		{"60 ESC alone", []string{"\x1b", "]7501;?\x07"}, events(query())},
		{"61 three reads", []string{"\x1b]75", "01;state=wor", "king:app=codex\x1b\\"}, events(root(osc7501.StateWorking))},
		{"62 split terminator", []string{"\x1b]7501;state=idle:app=codex\x1b", "\\"}, events(root(osc7501.StateIdle))},
		{"63 BEL in the next read", []string{"\x1b]7501;state=idle:app=x", "\x07tail"}, events(root(osc7501.StateIdle))},
		{"64 empty read", []string{"\x1b]7501;?", "", "\x1b\\"}, events(query())},
		{"65 split value", []string{"\x1b]7501;state=blocked:kind=permis", "sion:app=antigravity\x07"}, events(root(osc7501.StateBlocked))},
	}
}

func overCapSequence() string {
	return "\x1b]7501;state=idle:title=" + strings.Repeat("A", osc7501.MaxSequenceBytes+1) + "\x07"
}

func lengthCapVectors() []vector {
	return []vector{
		{"70 over the cap", one(overCapSequence()), nil},
		{"71 recovers after the cap", one(overCapSequence() + "\x1b]7501;state=working:app=x\x07"), events(root(osc7501.StateWorking))},
	}
}

func allVectors() []vector {
	var all []vector
	all = append(all, singleSequenceVectors()...)
	all = append(all, silentVectors()...)
	all = append(all, surroundedVectors()...)
	all = append(all, chunkedVectors()...)
	all = append(all, lengthCapVectors()...)
	return all
}

func TestSequencesThatProduceNoEvent(t *testing.T) {
	runVectors(t, silentVectors())
}

func TestSeveralEventsAndSurroundingBytes(t *testing.T) {
	runVectors(t, surroundedVectors())
}

func TestSequencesSplitAcrossReads(t *testing.T) {
	runVectors(t, chunkedVectors())
}

func TestLengthCap(t *testing.T) {
	runVectors(t, lengthCapVectors())
}

func TestUnterminatedSequenceReportsOnceItsTerminatorArrives(t *testing.T) {
	parser := &osc7501.Parser{}
	assertEvents(t, parser.Feed([]byte("\x1b]7501;state=working")), nil)
	assertEvents(t, parser.Feed([]byte("\x07")), events(root(osc7501.StateWorking)))
}

func TestSequenceAtTheCapIsStillReported(t *testing.T) {
	head := "7501;state=idle:title="
	filler := strings.Repeat("A", osc7501.MaxSequenceBytes-len(head))
	got := (&osc7501.Parser{}).Feed([]byte("\x1b]" + head + filler + "\x07"))
	assertEvents(t, got, events(root(osc7501.StateIdle)))
}

func TestIDWithoutEqualsSignIsNotAChild(t *testing.T) {
	got := (&osc7501.Parser{}).Feed([]byte("\x1b]7501;state=idle:id\x07"))
	assertEvents(t, got, events(root(osc7501.StateIdle)))
}

func TestEveryVectorSplitAtEveryBytePosition(t *testing.T) {
	for _, v := range allVectors() {
		t.Run(v.name, func(t *testing.T) {
			input := strings.Join(v.chunks, "")
			for position := 0; position <= len(input); position++ {
				got := feedAll(&osc7501.Parser{}, []string{input[:position], input[position:]})
				if len(got) == 0 && len(v.events) == 0 {
					continue
				}
				if !reflect.DeepEqual(got, v.events) {
					t.Fatalf("split at %d: events = %v, want %v", position, got, v.events)
				}
			}
		})
	}
}

func TestEveryVectorFedOneByteAtATime(t *testing.T) {
	for _, v := range allVectors() {
		t.Run(v.name, func(t *testing.T) {
			input := strings.Join(v.chunks, "")
			assertEvents(t, feedAll(&osc7501.Parser{}, strings.Split(input, "")), v.events)
		})
	}
}

func TestOtherSequencesAreNotBuffered(t *testing.T) {
	parser := &osc7501.Parser{}
	parser.Feed([]byte("\x1b]52;c;" + strings.Repeat("A", 100)))
	if parser.BufferedBytes() != 0 {
		t.Fatalf("BufferedBytes = %d, want 0", parser.BufferedBytes())
	}
}

func FuzzFeed(f *testing.F) {
	for _, v := range allVectors() {
		f.Add([]byte(strings.Join(v.chunks, "")), 3)
	}
	f.Fuzz(func(t *testing.T, input []byte, split int) {
		whole := (&osc7501.Parser{}).Feed(input)

		chunkBytes := split%16 + 1
		if chunkBytes < 1 {
			chunkBytes = 1
		}
		parser := &osc7501.Parser{}
		var chunked []osc7501.Event
		for start := 0; start < len(input); start += chunkBytes {
			end := min(start+chunkBytes, len(input))
			chunked = append(chunked, parser.Feed(input[start:end])...)
			if parser.BufferedBytes() > osc7501.MaxSequenceBytes {
				t.Fatalf("BufferedBytes = %d, over the cap %d", parser.BufferedBytes(), osc7501.MaxSequenceBytes)
			}
		}

		if len(whole) != len(chunked) || (len(whole) > 0 && !reflect.DeepEqual(whole, chunked)) {
			t.Fatalf("whole = %v, chunked = %v", whole, chunked)
		}
		if len(whole) > len(input)/len("\x1b]7501;?\x07") {
			t.Fatalf("%d events from %d bytes", len(whole), len(input))
		}
	})
}
