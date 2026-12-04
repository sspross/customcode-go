package terminalsocket

import (
	"context"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/wire"
)

func (s sockets) runtimeBoundTo(connection *outposthub.Connection, terminalID uint32) (runtime *terminal.Runtime, bound bool) {
	if !s.bound.isBoundTo(terminalID, connection.MachineID()) {
		return nil, false
	}
	return s.terminals.Get(int(terminalID))
}

func (s sockets) finishSpawn(_ context.Context, connection *outposthub.Connection, result wire.SpawnResult) error {
	if runtime, bound := s.runtimeBoundTo(connection, result.TerminalID); bound {
		runtime.FinishSpawn(result.OK, result.Error)
	}
	return nil
}

func (s sockets) endOnExit(_ context.Context, connection *outposthub.Connection, exit wire.Exit) error {
	runtime, bound := s.runtimeBoundTo(connection, exit.TerminalID)
	if !bound {
		return nil
	}
	s.bound.release(exit.TerminalID)
	runtime.FeedExit(exit.ExitCode)
	return nil
}

func (s sockets) feedOutput(_ context.Context, connection *outposthub.Connection, terminalID uint32, payload []byte) error {
	if runtime, bound := s.runtimeBoundTo(connection, terminalID); bound {
		runtime.FeedOutput(payload)
	}
	return nil
}
