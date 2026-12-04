package outpostpty

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"

	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

type Options struct {
	Environ       func() []string
	HomeDirectory string
	Logger        *slog.Logger
}

type Manager struct {
	environ        func() []string
	homeDirectory  string
	logger         *slog.Logger
	activeEndpoint func() string

	lock      sync.Mutex
	terminals map[uint32]*terminal
	session   *outpost.Session
}

func New(options Options) *Manager {
	manager := &Manager{
		environ:        options.Environ,
		homeDirectory:  options.HomeDirectory,
		logger:         options.Logger,
		activeEndpoint: func() string { return "" },
		terminals:      map[uint32]*terminal{},
	}
	if manager.environ == nil {
		manager.environ = os.Environ
	}
	if manager.homeDirectory == "" {
		manager.homeDirectory, _ = os.UserHomeDir()
	}
	if manager.logger == nil {
		manager.logger = slog.New(slog.DiscardHandler)
	}
	return manager
}

func (manager *Manager) Register(client *outpost.Client) {
	manager.activeEndpoint = client.ActiveEndpoint
	client.Handle(wire.Spawn{}.Type(), manager.handleSpawn)
	client.Handle(wire.Kill{}.Type(), manager.handleKill)
	client.Handle(wire.Resize{}.Type(), manager.handleResize)
	client.Handle(wire.Pause{}.Type(), manager.handlePause)
	client.Handle(wire.Resume{}.Type(), manager.handleResume)
	client.HandleFrames(manager.handleInput)
}

func (manager *Manager) Terminals() wire.HelloTerminals {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	announced := make(wire.HelloTerminals, 0, len(manager.terminals))
	for terminalID := range manager.terminals {
		announced = append(announced, wire.HelloTerminal{TerminalID: terminalID, Alive: true})
	}
	slices.SortFunc(announced, func(left, right wire.HelloTerminal) int {
		return int(int64(left.TerminalID) - int64(right.TerminalID))
	})
	return announced
}

func (manager *Manager) Close() {
	manager.lock.Lock()
	held := manager.terminals
	manager.terminals = map[uint32]*terminal{}
	manager.lock.Unlock()
	for _, terminal := range held {
		terminal.endSilently()
	}
}

func (manager *Manager) currentSession() *outpost.Session {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	return manager.session
}

func (manager *Manager) serving(session *outpost.Session, terminalID uint32) *terminal {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	manager.session = session
	return manager.terminals[terminalID]
}

func (manager *Manager) take(session *outpost.Session, terminalID uint32) *terminal {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	manager.session = session
	taken := manager.terminals[terminalID]
	delete(manager.terminals, terminalID)
	return taken
}

func (manager *Manager) hold(terminal *terminal) {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	manager.terminals[terminal.id] = terminal
}

func (manager *Manager) forget(terminal *terminal) {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	if manager.terminals[terminal.id] == terminal {
		delete(manager.terminals, terminal.id)
	}
}

func unexpected(handler string, message wire.Message) error {
	return fmt.Errorf("outpostpty: %s handler got a %q message", handler, message.Type())
}

func (manager *Manager) handleSpawn(ctx context.Context, session *outpost.Session, message wire.Message) error {
	spawn, isSpawn := message.(wire.Spawn)
	if !isSpawn {
		return unexpected("spawn", message)
	}
	if replaced := manager.take(session, spawn.TerminalID); replaced != nil {
		replaced.endSilently()
	}
	directory := expandTilde(spawn.Dir, manager.homeDirectory)
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return manager.refuseSpawn(ctx, session, spawn.TerminalID, noSuchDirectoryText+directory)
	}
	terminal, err := manager.start(spawn, directory)
	if err != nil {
		return manager.refuseSpawn(ctx, session, spawn.TerminalID, err.Error())
	}
	manager.hold(terminal)
	manager.logger.Info("spawn", "terminal_id", spawn.TerminalID, "dir", directory)
	err = session.Send(ctx, wire.SpawnResult{TerminalID: spawn.TerminalID, OK: true})
	terminal.run()
	return err
}

func (manager *Manager) refuseSpawn(ctx context.Context, session *outpost.Session, terminalID uint32, reason string) error {
	manager.logger.Warn("spawn failed", "terminal_id", terminalID, "error", reason)
	return session.Send(ctx, wire.SpawnResult{TerminalID: terminalID, OK: false, Error: reason})
}

func (manager *Manager) handleKill(_ context.Context, session *outpost.Session, message wire.Message) error {
	kill, isKill := message.(wire.Kill)
	if !isKill {
		return unexpected("kill", message)
	}
	if killed := manager.take(session, kill.TerminalID); killed != nil {
		killed.endSilently()
		manager.logger.Info("kill", "terminal_id", kill.TerminalID)
	}
	return nil
}

func (manager *Manager) handleResize(_ context.Context, session *outpost.Session, message wire.Message) error {
	resize, isResize := message.(wire.Resize)
	if !isResize {
		return unexpected("resize", message)
	}
	if terminal := manager.serving(session, resize.TerminalID); terminal != nil {
		terminal.resize(resize.Cols, resize.Rows)
	}
	return nil
}

func (manager *Manager) handlePause(_ context.Context, session *outpost.Session, message wire.Message) error {
	pause, isPause := message.(wire.Pause)
	if !isPause {
		return unexpected("pause", message)
	}
	if terminal := manager.serving(session, pause.TerminalID); terminal != nil {
		terminal.flow.pause()
	}
	return nil
}

func (manager *Manager) handleResume(_ context.Context, session *outpost.Session, message wire.Message) error {
	resume, isResume := message.(wire.Resume)
	if !isResume {
		return unexpected("resume", message)
	}
	if terminal := manager.serving(session, resume.TerminalID); terminal != nil {
		terminal.flow.resume()
	}
	return nil
}

func (manager *Manager) handleInput(_ context.Context, session *outpost.Session, terminalID uint32, payload []byte) error {
	if terminal := manager.serving(session, terminalID); terminal != nil {
		terminal.input.add(payload)
	}
	return nil
}
