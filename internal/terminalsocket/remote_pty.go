package terminalsocket

import (
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminal"
	"github.com/sspross/customcode-go/internal/wire"
)

const maxStdinFrameBytes = 64 * 1024

type remotePTY struct {
	connection *outposthub.Connection
	terminalID uint32
	bound      *bindings

	beforeTheOutpostHearsOfTheSpawn func()
}

func (pty remotePTY) Spawn(request terminal.SpawnRequest) {
	if pty.beforeTheOutpostHearsOfTheSpawn != nil {
		pty.beforeTheOutpostHearsOfTheSpawn()
	}
	pty.bound.bindSpawnedOn(pty.terminalID, pty.connection)
	_ = pty.connection.Send(wire.Spawn{
		TerminalID:      pty.terminalID,
		Dir:             request.Dir,
		Env:             request.Env,
		Cols:            request.Cols,
		Rows:            request.Rows,
		ScrollbackBytes: request.ScrollbackBytes,
	})
}

func (pty remotePTY) Write(data []byte) {
	for start := 0; start < len(data); start += maxStdinFrameBytes {
		_ = pty.connection.SendFrame(pty.terminalID, data[start:min(start+maxStdinFrameBytes, len(data))])
	}
}

func (pty remotePTY) Resize(cols, rows int) {
	_ = pty.connection.Send(wire.Resize{TerminalID: pty.terminalID, Cols: cols, Rows: rows})
}

func (pty remotePTY) PauseReading() {
	_ = pty.connection.Send(wire.Pause{TerminalID: pty.terminalID})
}

func (pty remotePTY) ResumeReading() {
	_ = pty.connection.Send(wire.Resume{TerminalID: pty.terminalID})
}

func (pty remotePTY) Kill() {
	_ = pty.connection.Send(wire.Kill{TerminalID: pty.terminalID})
	pty.bound.release(pty.terminalID)
}
