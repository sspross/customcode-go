package wire

import (
	"encoding/binary"
	"errors"
)

const terminalIDBytes = 4

var ErrShortFrame = errors.New("wire: binary frame is shorter than its terminal id")

func EncodeFrame(terminalID uint32, payload []byte) []byte {
	frame := make([]byte, terminalIDBytes, terminalIDBytes+len(payload))
	binary.BigEndian.PutUint32(frame, terminalID)
	return append(frame, payload...)
}

func DecodeFrame(frame []byte) (terminalID uint32, payload []byte, err error) {
	if len(frame) < terminalIDBytes {
		return 0, nil, ErrShortFrame
	}
	return binary.BigEndian.Uint32(frame), frame[terminalIDBytes:], nil
}
