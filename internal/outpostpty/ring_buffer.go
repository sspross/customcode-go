package outpostpty

const (
	defaultScrollbackBytes = 1_000_000
	replayChunkBytes       = 65536
)

type ringBuffer struct {
	maxBytes int
	held     []byte
}

func newRingBuffer(scrollbackBytes int) ringBuffer {
	if scrollbackBytes <= 0 {
		scrollbackBytes = defaultScrollbackBytes
	}
	return ringBuffer{maxBytes: scrollbackBytes}
}

func (buffer *ringBuffer) append(chunk []byte) {
	if len(chunk) >= buffer.maxBytes {
		buffer.held = append(buffer.held[:0], chunk[len(chunk)-buffer.maxBytes:]...)
		return
	}
	if overflow := len(buffer.held) + len(chunk) - buffer.maxBytes; overflow > 0 {
		buffer.held = buffer.held[:copy(buffer.held, buffer.held[overflow:])]
	}
	buffer.held = append(buffer.held, chunk...)
}

func (buffer *ringBuffer) clear() {
	buffer.held = nil
}
