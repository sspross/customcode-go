package terminal

import (
	"regexp"
	"sync"
	"time"
)

const (
	DefaultCols = 80
	DefaultRows = 24

	outboundHighWaterFrames     = 32
	outboundLowWaterFrames      = 8
	outputCoalesceWindow        = 5 * time.Millisecond
	replayChunkBytes            = 64 * 1024
	respawnedType               = "respawned"
	unreachableType             = "unreachable"
	reachableType               = "reachable"
	replayStrippedHyperlink     = `\x1b\]8;[^\x07\x1b]*(?:\x07|\x1b\\)`
	replayStrippedColourQueries = `\x1b\]1[01];\?(?:\x07|\x1b\\)`
	replayStrippedStatusQueries = `\x1b\[\??[56]n`
)

var replayStripped = regexp.MustCompile(replayStrippedHyperlink + "|" + replayStrippedColourQueries + "|" + replayStrippedStatusQueries)

type Runtime struct {
	scrollbackBytes int

	lock             sync.Mutex
	buffer           *ringBuffer
	viewers          map[*Viewer]struct{}
	pendingOutput    []byte
	coalescing       bool
	coalesceWindow   *time.Timer
	windowGeneration int
	pty              RemotePTY
	readingPaused    bool
	started          bool
	spawning         bool
	ended            bool
	unreachable      bool
	closed           bool
	exitCode         *int
	spawnError       *string
	lastCols         int
	lastRows         int
}

func newRuntime(scrollbackBytes int) *Runtime {
	return &Runtime{scrollbackBytes: scrollbackBytes, buffer: newRingBuffer(scrollbackBytes), viewers: map[*Viewer]struct{}{}}
}

func (runtime *Runtime) Start(pty RemotePTY, dir string, env map[string]string) (requested bool) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed || runtime.started || len(runtime.viewers) == 0 {
		return false
	}
	runtime.spawn(pty, dir, env)
	return true
}

func (runtime *Runtime) Respawn(pty RemotePTY, dir string, env map[string]string) (requested bool) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed || runtime.isLive() {
		return false
	}
	runtime.broadcast(bare(respawnedType))
	runtime.spawn(pty, dir, env)
	return true
}

func (runtime *Runtime) isLive() bool {
	return runtime.started && !runtime.ended
}

func (runtime *Runtime) spawn(pty RemotePTY, dir string, env map[string]string) {
	runtime.started = true
	runtime.spawning = true
	runtime.ended = false
	runtime.exitCode = nil
	runtime.spawnError = nil
	runtime.buffer = newRingBuffer(runtime.scrollbackBytes)
	runtime.pty = pty
	runtime.readingPaused = false
	runtime.becomeReachable()
	request := SpawnRequest{Dir: dir, Env: env, Cols: DefaultCols, Rows: DefaultRows, ScrollbackBytes: runtime.scrollbackBytes}
	if runtime.lastCols > 0 && runtime.lastRows > 0 {
		request.Cols, request.Rows = runtime.lastCols, runtime.lastRows
	}
	pty.Spawn(request)
}

func (runtime *Runtime) RefuseSpawn(reason string) (refused bool) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed || runtime.isLive() {
		return false
	}
	runtime.spawning = false
	runtime.ended = true
	runtime.exitCode = nil
	runtime.spawnError = &reason
	runtime.pty = nil
	runtime.flushPendingOutput()
	runtime.broadcast(spawnFailed(reason))
	return true
}

func (runtime *Runtime) FinishSpawn(ok bool, reason string) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if !runtime.spawning {
		return
	}
	runtime.spawning = false
	if ok {
		return
	}
	runtime.ended = true
	runtime.spawnError = &reason
	runtime.pty = nil
	runtime.broadcast(spawnFailed(reason))
}

func (runtime *Runtime) FeedOutput(chunk []byte) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	runtime.buffer.append(chunk)
	if runtime.coalescing {
		runtime.pendingOutput = append(runtime.pendingOutput, chunk...)
		return
	}
	runtime.fanOut(Frame{Data: chunk})
	runtime.openCoalesceWindow()
}

func (runtime *Runtime) FeedExit(exitCode *int) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.ended {
		return
	}
	runtime.spawning = false
	runtime.ended = true
	runtime.exitCode = exitCode
	runtime.pty = nil
	runtime.broadcast(exited(exitCode))
}

func (runtime *Runtime) MarkUnreachable() {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed || runtime.unreachable {
		return
	}
	runtime.unreachable = true
	runtime.broadcast(bare(unreachableType))
}

func (runtime *Runtime) MarkReachable() {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	runtime.becomeReachable()
}

func (runtime *Runtime) becomeReachable() {
	if !runtime.unreachable {
		return
	}
	runtime.unreachable = false
	runtime.broadcast(bare(reachableType))
}

func (runtime *Runtime) MarkAlive(pty RemotePTY) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed {
		return
	}
	runtime.started = true
	runtime.spawning = false
	runtime.ended = false
	runtime.exitCode = nil
	runtime.spawnError = nil
	runtime.pty = pty
	runtime.readingPaused = false
	runtime.becomeReachable()
}

func (runtime *Runtime) Started() bool {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	return runtime.started
}

func (runtime *Runtime) Live() bool {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	return runtime.isLive()
}

func (runtime *Runtime) Watched() bool {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	return len(runtime.viewers) > 0
}

func (runtime *Runtime) Attach(send Send) *Viewer {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	runtime.flushPendingOutput()
	viewer := newViewer(runtime, send)
	replay := replayStripped.ReplaceAll(runtime.buffer.snapshot(), nil)
	for start := 0; start < len(replay); start += replayChunkBytes {
		viewer.enqueue(Frame{Data: replay[start:min(start+replayChunkBytes, len(replay))]})
	}
	if runtime.ended {
		if runtime.spawnError != nil {
			viewer.enqueue(spawnFailed(*runtime.spawnError))
		} else {
			viewer.enqueue(exited(runtime.exitCode))
		}
	}
	if runtime.unreachable {
		viewer.enqueue(bare(unreachableType))
	}
	if !runtime.closed {
		runtime.viewers[viewer] = struct{}{}
	}
	go viewer.sendQueuedFrames()
	return viewer
}

func (runtime *Runtime) Detach(viewer *Viewer) {
	viewer.stopSending()
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	delete(runtime.viewers, viewer)
	runtime.resumeReadingOnceDrained()
}

func (runtime *Runtime) Write(data []byte) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.pty != nil {
		runtime.pty.Write(data)
	}
}

func (runtime *Runtime) Resize(cols, rows int) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	runtime.lastCols, runtime.lastRows = cols, rows
	if runtime.pty != nil {
		runtime.pty.Resize(cols, rows)
	}
}

func (runtime *Runtime) close() {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if runtime.closed {
		return
	}
	if runtime.pty != nil && runtime.isLive() {
		runtime.pty.Kill()
	}
	runtime.pty = nil
	runtime.spawning = false
	runtime.ended = true
	runtime.closed = true
	runtime.broadcast(exited(runtime.exitCode))
	clear(runtime.viewers)
}

func (runtime *Runtime) broadcast(frame Frame) {
	runtime.flushPendingOutput()
	for viewer := range runtime.viewers {
		viewer.enqueue(frame)
	}
}

func (runtime *Runtime) fanOut(output Frame) {
	stalled := false
	for viewer := range runtime.viewers {
		viewer.enqueue(output)
		stalled = stalled || viewer.backlog() >= outboundHighWaterFrames
	}
	if stalled && runtime.pty != nil && !runtime.readingPaused {
		runtime.readingPaused = true
		runtime.pty.PauseReading()
	}
}

func (runtime *Runtime) openCoalesceWindow() {
	runtime.coalescing = true
	runtime.windowGeneration++
	generation := runtime.windowGeneration
	runtime.coalesceWindow = time.AfterFunc(outputCoalesceWindow, func() { runtime.coalesceWindowElapsed(generation) })
}

func (runtime *Runtime) coalesceWindowElapsed(generation int) {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	if !runtime.coalescing || generation != runtime.windowGeneration {
		return
	}
	runtime.coalescing = false
	if runtime.takePendingOutput() {
		runtime.openCoalesceWindow()
	}
}

func (runtime *Runtime) flushPendingOutput() {
	if runtime.coalescing {
		runtime.coalesceWindow.Stop()
		runtime.coalescing = false
	}
	runtime.takePendingOutput()
}

func (runtime *Runtime) takePendingOutput() (hadOutput bool) {
	if len(runtime.pendingOutput) == 0 {
		return false
	}
	pending := runtime.pendingOutput
	runtime.pendingOutput = nil
	runtime.fanOut(Frame{Data: pending})
	return true
}

func (runtime *Runtime) noteDrained() {
	runtime.lock.Lock()
	defer runtime.lock.Unlock()
	runtime.resumeReadingOnceDrained()
}

func (runtime *Runtime) resumeReadingOnceDrained() {
	if runtime.pty == nil || !runtime.readingPaused {
		return
	}
	for viewer := range runtime.viewers {
		if viewer.backlog() > outboundLowWaterFrames {
			return
		}
	}
	runtime.readingPaused = false
	runtime.pty.ResumeReading()
}
