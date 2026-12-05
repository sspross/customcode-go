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
	client.Handle(wire.Attach{}.Type(), manager.handleAttach)
	client.OnConnect(manager.forgetAnnouncedExits)
	client.OnConnect(manager.reportAgentStatesAgain)
	client.HandleFrames(manager.handleInput)
}

func (manager *Manager) Terminals() wire.HelloTerminals {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	announced := make(wire.HelloTerminals, 0, len(manager.terminals))
	for terminalID, terminal := range manager.terminals {
		if !terminal.exited.Load() {
			announced = append(announced, wire.HelloTerminal{TerminalID: terminalID, Alive: true})
			continue
		}
		terminal.exitAnnounced = true
		announced = append(announced, wire.HelloTerminal{TerminalID: terminalID, Alive: false, ExitCode: terminal.exitCode})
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
		terminal.endSilently(context.Background(), nil)
	}
}

func (manager *Manager) connectedSession() *outpost.Session {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	return manager.session
}

func (manager *Manager) reportAgentStatesAgain(ctx context.Context, session *outpost.Session) {
	manager.lock.Lock()
	manager.session = session
	held := make([]*terminal, 0, len(manager.terminals))
	for _, terminal := range manager.terminals {
		held = append(held, terminal)
	}
	manager.lock.Unlock()
	slices.SortFunc(held, func(left, right *terminal) int {
		return int(int64(left.id) - int64(right.id))
	})
	for _, terminal := range held {
		terminal.reportAgentStateAgain(ctx, session)
	}
}

func (manager *Manager) forgetAnnouncedExits(context.Context, *outpost.Session) {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	for terminalID, terminal := range manager.terminals {
		if terminal.exitAnnounced {
			delete(manager.terminals, terminalID)
		}
	}
}

func (manager *Manager) serving(terminalID uint32) *terminal {
	manager.lock.Lock()
	defer manager.lock.Unlock()
	return manager.terminals[terminalID]
}

func (manager *Manager) running(terminalID uint32) *terminal {
	if terminal := manager.serving(terminalID); terminal != nil && !terminal.exited.Load() {
		return terminal
	}
	return nil
}

func (manager *Manager) take(terminalID uint32) *terminal {
	manager.lock.Lock()
	defer manager.lock.Unlock()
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
	if replaced := manager.take(spawn.TerminalID); replaced != nil {
		replaced.endSilently(ctx, session)
	}
	directory := expandTilde(spawn.Dir, manager.homeDirectory)
	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		return manager.refuseSpawn(ctx, session, spawn.TerminalID, noSuchDirectoryText+directory)
	}
	terminal, err := manager.start(session, spawn, directory)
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

func (manager *Manager) handleKill(ctx context.Context, session *outpost.Session, message wire.Message) error {
	kill, isKill := message.(wire.Kill)
	if !isKill {
		return unexpected("kill", message)
	}
	if killed := manager.take(kill.TerminalID); killed != nil {
		killed.endSilently(ctx, session)
		manager.logger.Info("kill", "terminal_id", kill.TerminalID)
	}
	return nil
}

func (manager *Manager) handleResize(_ context.Context, _ *outpost.Session, message wire.Message) error {
	resize, isResize := message.(wire.Resize)
	if !isResize {
		return unexpected("resize", message)
	}
	if terminal := manager.running(resize.TerminalID); terminal != nil {
		terminal.resize(resize.Cols, resize.Rows)
	}
	return nil
}

func (manager *Manager) handlePause(_ context.Context, _ *outpost.Session, message wire.Message) error {
	pause, isPause := message.(wire.Pause)
	if !isPause {
		return unexpected("pause", message)
	}
	if terminal := manager.running(pause.TerminalID); terminal != nil {
		terminal.flow.pause()
	}
	return nil
}

func (manager *Manager) handleResume(_ context.Context, _ *outpost.Session, message wire.Message) error {
	resume, isResume := message.(wire.Resume)
	if !isResume {
		return unexpected("resume", message)
	}
	if terminal := manager.running(resume.TerminalID); terminal != nil {
		terminal.flow.resume()
	}
	return nil
}

func (manager *Manager) handleInput(_ context.Context, _ *outpost.Session, terminalID uint32, payload []byte) error {
	if terminal := manager.running(terminalID); terminal != nil {
		terminal.input.add(payload)
	}
	return nil
}

func (manager *Manager) handleAttach(ctx context.Context, session *outpost.Session, message wire.Message) error {
	attach, isAttach := message.(wire.Attach)
	if !isAttach {
		return unexpected("attach", message)
	}
	terminal := manager.serving(attach.TerminalID)
	if terminal == nil {
		manager.logger.Debug("attach for unknown terminal", "terminal_id", attach.TerminalID)
		return nil
	}
	replayedBytes, err := terminal.attach(ctx, session)
	if err != nil {
		return err
	}
	manager.logger.Info("attach", "terminal_id", attach.TerminalID, "replayed_bytes", replayedBytes)
	return nil
}
