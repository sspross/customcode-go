package terminalsocket_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/wire"
)

const (
	floodChunkBytes       = 512 * 1024
	maxFloodChunks        = 400
	coalesceWindowAndMore = 7 * time.Millisecond
)

func TestAStalledViewerPausesTheShellAndDrainingResumesIt(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, reading := stack.started(place)
	terminalID := uint32(place.terminalID)
	stalled := stack.silentViewer(place.terminalID)
	paused := make(chan wire.Message, 1)
	go func() { paused <- outpost.Next() }()
	chunk := bytes.Repeat([]byte("x"), floodChunkBytes)

	sentChunks := 0
	for wasPaused := false; !wasPaused; {
		if sentChunks == maxFloodChunks {
			t.Fatalf("no pause after %d chunks of %d bytes to a viewer that reads nothing", sentChunks, floodChunkBytes)
		}
		outpost.SendFrame(terminalID, chunk)
		sentChunks++
		select {
		case message := <-paused:
			if message != (wire.Pause{TerminalID: terminalID}) {
				t.Fatalf("the Outpost got %#v; want the pause of terminal %d", message, terminalID)
			}
			wasPaused = true
		case <-time.After(coalesceWindowAndMore):
		}
	}

	stalled.startReading()

	expectMessage(t, outpost, wire.Resume{TerminalID: terminalID})
	for _, viewer := range []*viewer{reading, stalled} {
		received := 0
		for received < sentChunks*floodChunkBytes {
			frame := viewer.next()
			if frame.isControl {
				t.Fatalf("control frame %s inside the output", frame.data)
			}
			received += len(frame.data)
		}
		if received != sentChunks*floodChunkBytes {
			t.Fatalf("a viewer received %d bytes; want the %d bytes printed", received, sentChunks*floodChunkBytes)
		}
	}
}

func TestAStalledViewerThatLeavesResumesTheShell(t *testing.T) {
	stack := newStack(t)
	place := stack.workplace()
	outpost, _ := stack.started(place)
	terminalID := uint32(place.terminalID)
	stalled := stack.silentViewer(place.terminalID)
	paused := make(chan wire.Message, 1)
	go func() { paused <- outpost.Next() }()
	chunk := bytes.Repeat([]byte("x"), floodChunkBytes)
	for sentChunks, wasPaused := 0, false; !wasPaused; sentChunks++ {
		if sentChunks == maxFloodChunks {
			t.Fatalf("no pause after %d chunks", sentChunks)
		}
		outpost.SendFrame(terminalID, chunk)
		select {
		case <-paused:
			wasPaused = true
		case <-time.After(coalesceWindowAndMore):
		}
	}

	_ = stalled.socket.CloseNow()

	expectMessage(t, outpost, wire.Resume{TerminalID: terminalID})
}
