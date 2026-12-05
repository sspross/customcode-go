package outpost

import (
	"context"
	"errors"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/wire"
)

const outboxFrames = 256

var ErrDisconnected = errors.New("outpost: the connection of this session has ended")

type outboundFrame struct {
	messageType websocket.MessageType
	data        []byte
	written     chan struct{}
}

type Session struct {
	outbox chan outboundFrame
	ended  chan struct{}
}

func newSession() *Session {
	return &Session{outbox: make(chan outboundFrame, outboxFrames), ended: make(chan struct{})}
}

func (session *Session) Send(ctx context.Context, message wire.Message) error {
	encoded, err := wire.Encode(message)
	if err != nil {
		return err
	}
	return session.enqueue(ctx, outboundFrame{messageType: websocket.MessageText, data: encoded})
}

func (session *Session) SendAndWaitUntilWritten(ctx context.Context, message wire.Message) error {
	encoded, err := wire.Encode(message)
	if err != nil {
		return err
	}
	written := make(chan struct{})
	if err := session.enqueue(ctx, outboundFrame{messageType: websocket.MessageText, data: encoded, written: written}); err != nil {
		return err
	}
	select {
	case <-written:
		return nil
	case <-session.ended:
		return ErrDisconnected
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (session *Session) SendFrame(ctx context.Context, terminalID uint32, payload []byte) error {
	return session.enqueue(ctx, outboundFrame{messageType: websocket.MessageBinary, data: wire.EncodeFrame(terminalID, payload)})
}

func (session *Session) enqueue(ctx context.Context, frame outboundFrame) error {
	select {
	case <-session.ended:
		return ErrDisconnected
	default:
	}
	select {
	case session.outbox <- frame:
		return nil
	case <-session.ended:
		return ErrDisconnected
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (session *Session) writeFrames(ctx context.Context, conn *websocket.Conn) error {
	for {
		select {
		case frame := <-session.outbox:
			if err := conn.Write(ctx, frame.messageType, frame.data); err != nil {
				return err
			}
			if frame.written != nil {
				close(frame.written)
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
