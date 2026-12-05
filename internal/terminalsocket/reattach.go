package terminalsocket

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminaltoken"
	"github.com/sspross/customcode-go/internal/wire"
)

func (s sockets) markUnreachable(connection *outposthub.Connection) {
	s.bound.machineTurn.Lock()
	defer s.bound.machineTurn.Unlock()
	if _, returned := s.hub.Connection(connection.MachineID()); returned {
		return
	}
	for _, terminalID := range s.bound.terminalsOf(connection.MachineID()) {
		if runtime, held := s.terminals.Get(int(terminalID)); held {
			runtime.MarkUnreachable()
		}
	}
}

func (s sockets) reattach(ctx context.Context, connection *outposthub.Connection, _ wire.Hello) {
	s.bound.machineTurn.Lock()
	defer s.bound.machineTurn.Unlock()
	s.reattachOnceInMachineTurn(ctx, connection)
}

func (s sockets) reattachOnceInMachineTurn(ctx context.Context, connection *outposthub.Connection) {
	if !s.bound.takeReattachOf(connection) {
		return
	}
	defer s.bound.noteReattachSettledOver(connection)
	machineID := connection.MachineID()
	announcedAtHello := connection.TerminalsAnnouncedAtHello()
	hasRow, err := s.rowsOn(ctx, machineID, announcedAtHello)
	if err != nil {
		slog.ErrorContext(ctx, "announced terminals could not be compared with their rows", "machine_id", machineID, "error", err)
		return
	}
	announced := map[uint32]bool{}
	for _, terminal := range announcedAtHello {
		announced[terminal.TerminalID] = true
		if !hasRow[terminal.TerminalID] {
			if terminal.Alive {
				_ = connection.Send(wire.Kill{TerminalID: terminal.TerminalID})
			}
			continue
		}
		runtime := s.terminals.GetOrCreate(int(terminal.TerminalID))
		if !terminal.Alive {
			s.bound.release(terminal.TerminalID)
			runtime.MarkReachable()
			runtime.FeedExit(terminal.ExitCode)
			continue
		}
		s.bound.bind(terminal.TerminalID, machineID)
		s.adoptToken(ctx, terminal.TerminalID)
		runtime.MarkAlive(remotePTY{connection: connection, terminalID: terminal.TerminalID, bound: s.bound})
		_ = connection.Send(wire.Attach{TerminalID: terminal.TerminalID})
		_ = connection.Send(wire.Resume{TerminalID: terminal.TerminalID})
	}
	for _, terminalID := range s.bound.terminalsOf(machineID) {
		if !announced[terminalID] && !s.bound.wasSpawnedOn(terminalID, connection) {
			s.settleUnannounced(ctx, terminalID)
		}
	}
}

func (s sockets) adoptToken(ctx context.Context, terminalID uint32) {
	token, err := terminaltoken.Of(ctx, s.store, int(terminalID))
	if err != nil {
		slog.ErrorContext(ctx, "announced terminal could not be given its token back", "terminal_id", terminalID, "error", err)
		return
	}
	s.tokens.Adopt(int(terminalID), token)
}

func (s sockets) settleUnannounced(ctx context.Context, terminalID uint32) {
	runtime, held := s.terminals.Get(int(terminalID))
	if !held {
		s.bound.release(terminalID)
		return
	}
	runtime.MarkReachable()
	if runtime.Started() {
		s.bound.release(terminalID)
		runtime.FeedExit(nil)
		return
	}
	if !runtime.Watched() {
		return
	}
	target, found, err := s.spawnTargetOf(ctx, terminalID)
	if err != nil {
		slog.ErrorContext(ctx, "waiting terminal could not read its project", "terminal_id", terminalID, "error", err)
		return
	}
	if found {
		s.requestInMachineTurn(ctx, runtime, runtime.Start, terminalID, target)
	}
}

func (s sockets) rowsOn(ctx context.Context, machineID int, announced []wire.HelloTerminal) (hasRow map[uint32]bool, err error) {
	hasRow = map[uint32]bool{}
	if len(announced) == 0 {
		return hasRow, nil
	}
	arguments := []any{machineID}
	for _, terminal := range announced {
		arguments = append(arguments, terminal.TerminalID)
	}
	rows, err := s.store.DB().QueryContext(ctx,
		`SELECT terminal.id FROM terminal
		 JOIN session ON session.id = terminal.session_id
		 JOIN project ON project.id = session.project_id
		 WHERE project.machine_id = ? AND terminal.id IN (?`+strings.Repeat(", ?", len(announced)-1)+`)`, arguments...)
	if err != nil {
		return nil, fmt.Errorf("read the announced terminals of machine %d: %w", machineID, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var terminalID uint32
		if err := rows.Scan(&terminalID); err != nil {
			return nil, fmt.Errorf("read an announced terminal of machine %d: %w", machineID, err)
		}
		hasRow[terminalID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the announced terminals of machine %d: %w", machineID, err)
	}
	return hasRow, nil
}
