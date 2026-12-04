package wire_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestEncodeFramePutsTheTerminalIDInFourBigEndianBytesBeforeThePayload(t *testing.T) {
	frame := wire.EncodeFrame(258, []byte("ls\n"))
	want := []byte{0x00, 0x00, 0x01, 0x02, 'l', 's', '\n'}
	if !bytes.Equal(frame, want) {
		t.Fatalf("frame = %v, want %v", frame, want)
	}
}

func TestDecodeFrameSplitsTheTerminalIDFromThePayload(t *testing.T) {
	terminalID, payload, err := wire.DecodeFrame([]byte{0x00, 0x00, 0x01, 0x02, 'l', 's', '\n'})
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if terminalID != 258 {
		t.Errorf("terminal id = %d, want 258", terminalID)
	}
	if string(payload) != "ls\n" {
		t.Errorf("payload = %q, want %q", payload, "ls\n")
	}
}

func TestFrameRoundTripsTheLargestTerminalID(t *testing.T) {
	frame := wire.EncodeFrame(4294967295, []byte{0x1b})
	if !bytes.Equal(frame, []byte{0xff, 0xff, 0xff, 0xff, 0x1b}) {
		t.Fatalf("frame = %v", frame)
	}
	terminalID, payload, err := wire.DecodeFrame(frame)
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if terminalID != 4294967295 {
		t.Errorf("terminal id = %d, want 4294967295", terminalID)
	}
	if !bytes.Equal(payload, []byte{0x1b}) {
		t.Errorf("payload = %v", payload)
	}
}

func TestDecodeFrameAcceptsAFrameWithAnEmptyPayload(t *testing.T) {
	terminalID, payload, err := wire.DecodeFrame([]byte{0x00, 0x00, 0x00, 0x07})
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if terminalID != 7 || len(payload) != 0 {
		t.Errorf("got id %d and payload %v, want 7 and an empty payload", terminalID, payload)
	}
}

func TestDecodeFrameRejectsAFrameShorterThanTheTerminalID(t *testing.T) {
	for _, frame := range [][]byte{nil, {}, {0x00}, {0x00, 0x00, 0x07}} {
		if _, _, err := wire.DecodeFrame(frame); !errors.Is(err, wire.ErrShortFrame) {
			t.Errorf("DecodeFrame(%v) error = %v, want ErrShortFrame", frame, err)
		}
	}
}

func TestEncodeFrameDoesNotAliasThePayload(t *testing.T) {
	payload := []byte("abc")
	frame := wire.EncodeFrame(1, payload)
	payload[0] = 'x'
	if string(frame[4:]) != "abc" {
		t.Errorf("frame payload = %q, want %q", frame[4:], "abc")
	}
}
