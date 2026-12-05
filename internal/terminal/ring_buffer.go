package terminal

type ringBuffer struct {
	maxBytes int
	data     []byte
}

func newRingBuffer(maxBytes int) *ringBuffer {
	return &ringBuffer{maxBytes: maxBytes}
}

func (buffer *ringBuffer) append(chunk []byte) {
	if len(chunk) >= buffer.maxBytes {
		buffer.data = append(buffer.data[:0], chunk[len(chunk)-buffer.maxBytes:]...)
		return
	}
	if overflow := len(buffer.data) + len(chunk) - buffer.maxBytes; overflow > 0 {
		buffer.data = buffer.data[:copy(buffer.data, buffer.data[overflow:])]
	}
	buffer.data = append(buffer.data, chunk...)
}

func (buffer *ringBuffer) snapshot() []byte {
	return append([]byte(nil), buffer.data...)
}
