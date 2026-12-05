package terminalsocket_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

const replayFrameBytes = 64 * 1024

func TestALateViewerGetsTheBufferReplayThenLiveOutput(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	outpost.SendFrame(uint32(place.terminalID), []byte("before the second viewer\r\n"))
	first.expectOutput("before the second viewer\r\n")

	late := stack.view(place.terminalID)
	late.expectOutput("before the second viewer\r\n")
	outpost.SendFrame(uint32(place.terminalID), []byte("live\r\n"))

	late.expectOutput("live\r\n")
	first.expectOutput("live\r\n")
}

func TestAClosedViewerLeavesTheShellRunningAndTheBufferFilling(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	outpost.SendFrame(uint32(place.terminalID), []byte("seen\r\n"))
	first.expectOutput("seen\r\n")

	first.close()
	outpost.SendFrame(uint32(place.terminalID), []byte("printed with no tab open\r\n"))
	returning := stack.view(place.terminalID)

	returning.expectOutput("seen\r\nprinted with no tab open\r\n")
	returning.typeInto("x")
	if got := outpost.NextFrame(); string(got.Payload) != "x" {
		t.Fatalf("the Outpost got %q; want the key of the returning viewer", got.Payload)
	}
	returning.say(`{"type":"resize","cols":90,"rows":20}`)
	expectMessage(t, outpost, wire.Resize{TerminalID: uint32(place.terminalID), Cols: 90, Rows: 20})
}

func TestTheReplayIsCutIntoFramesOfAtMost64KiB(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)
	printed := strings.Repeat("0123456789abcdef", 150_000/16)
	outpost.SendFrame(uint32(place.terminalID), []byte(printed))
	first.expectOutput(printed)

	late := stack.view(place.terminalID)

	for _, wantBytes := range []int{replayFrameBytes, replayFrameBytes, len(printed) - 2*replayFrameBytes} {
		if frame := late.next(); frame.isControl || len(frame.data) != wantBytes {
			t.Fatalf("replay frame of %d bytes (control: %v); want %d bytes of output", len(frame.data), frame.isControl, wantBytes)
		}
	}
}

func TestTheReplayStripsHyperlinksAndColourQueriesButLiveOutputKeepsThem(t *testing.T) {
	const (
		hyperlinked  = "\x1b]8;;https://docs.example/guide\x07the guide\x1b]8;;\x07 and \x1b]8;id=1;https://docs.example\x1b\\more\x1b]8;;\x1b\\"
		colourQuery  = "\x1b]10;?\x07\x1b]11;?\x1b\\"
		colourChange = "\x1b]11;#102030\x07"
		printed      = hyperlinked + colourQuery + colourChange + "\r\n"
		replayed     = "the guide and more" + colourChange + "\r\n"
	)
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)

	outpost.SendFrame(uint32(place.terminalID), []byte(printed))

	first.expectOutput(printed)
	late := stack.view(place.terminalID)
	late.expectOutput(replayed)
	late.expectQuiet()
}

func TestTheReplayStripsStatusQueriesSoALateViewerAnswersNoneButLiveOutputKeepsThem(t *testing.T) {
	const (
		cursorPositionQuery         = "\x1b[6n"
		extendedCursorPositionQuery = "\x1b[?6n"
		operatingStatusQuery        = "\x1b[5n"
		cursorMove                  = "\x1b[6;1H"
		eraseBelow                  = "\x1b[0J"
		printed                     = "prompt" + cursorPositionQuery + extendedCursorPositionQuery + operatingStatusQuery + cursorMove + eraseBelow + "\r\n"
		replayed                    = "prompt" + cursorMove + eraseBelow + "\r\n"
	)
	stack := newStack(t)
	place := stack.workplace()
	outpost, first := stack.started(place)

	outpost.SendFrame(uint32(place.terminalID), []byte(printed))

	first.expectOutput(printed)
	late := stack.view(place.terminalID)
	late.expectOutput(replayed)
	late.expectQuiet()
}
