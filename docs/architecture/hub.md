# Hub

`internal/outposthub` holds the connected Machines of one server.

## Dispatch is a registry

A feature registers a handler per message type on the hub (`outposthub.Handle`); the hub has no case per
feature. A second handler for one type panics at start, because two owners of one message is a bug no
test of either would catch. The hub is a value per server (`dependencies.Hub`), not a package variable,
so each test server has its own. A feature's live state is kept per hub for the same reason (`bindingsOf`,
`liveOf`, `machineReportsOf`).

Handlers run on the connection's read loop, one after the other. That is the ordering guarantee: a
feature sees a Machine's messages in the order the Machine sent them. Long work therefore leaves the
loop for its own goroutine.

## A connection is visible before its connect hooks ran

The hub lists a connection (`hub.Connection`) and queues `hello_ok` first, then runs the `OnConnect`
hooks, then starts to read. A request from a browser can reach the connection between the first and the
second step. Five bugs came from state that a connect hook was meant to set up:

1. **A spawned shell was ended.** A viewer spawned through the new connection before the reattach hook
   ran. The hook found a Terminal bound to the Machine but absent from the `hello`, took it for gone and
   released it, so the output of a running shell was dropped. A binding now remembers the connection its
   spawn went out on (`bindSpawnedOn`), the reattach leaves those alone, and a spawn takes the same lock
   as the reattach (`machineTurn`).
2. **A Terminal got a plain shell.** The Config Dir states of the `hello` were stored by a connect hook.
   A spawn in between saw a Machine that had reported nothing, passed the fitness gate and started
   without spawn variables or its token. The connection now carries what its `hello` said
   (`ConfigReportedAtHello`), and `workspace.ConfigStates` falls back to it until the first `tools`.
3. **A tunnel change was overruled.** The Editor Tunnel waited for a connection's first report in a
   connect hook, and a change the user asked for cleared that wait. A change asked for in between
   cleared nothing; the hook then armed the wait and the first report sent a second `enable` or
   `disable`. The store now remembers the connection the question is settled for (`settledOver`).
4. **A respawn was swallowed.** A Machine came back without a shell the server took for running. Until
   the reattach hook ran, the runtime still read as live, so a `respawn` a viewer sent in between was
   ignored, and the hook then ended the Terminal with nobody left to start it. The connection now
   carries the Terminals of its `hello` (`TerminalsAnnouncedAtHello`), and a spawn or a respawn runs the
   reattach itself when the hook has not yet (`reattachOnceInMachineTurn`); the reattach runs once per
   connection (`takeReattachOf`).
5. **Presence showed a shell the Machine had lost.** Until the reattach ran, the status poll and the
   count of running Terminals before an upgrade read the runtimes, which still held the picture of the
   connection before. A Machine back without its shell read as present, and a Machine back with a shell
   the server did not hold read as empty. Both now read the Terminals of the `hello`
   (`TerminalsAnnouncedAtHello`) until the reattach of that connection is through
   (`reattachSettledOver`), and the runtimes after it (`liveTerminalsOver`).

The rule that follows: state a request reads is never seeded by a connect hook. It is read from the
connection, or keyed on the `*outposthub.Connection` value. A hook is for acting on a connect (send
`attach`, start a reconcile), and a test for this window registers a blocking `OnConnect` first.

Hiding the connection until its hooks ran was weighed and not done. For the length of the hooks the
Machine would read as away, which is a window of its own: a viewer that attaches then waits for a
connect that already happened, the `kill` of a Terminal deleted then is never sent, and the disconnect
hook of the connection before it (`markUnreachable`) marks the Terminals unreachable that the reattach
just took back. Each of those needs a guard: a second hook after the connection shows, and a lock around
one Machine's connects and disconnects. Of the guards above only `bindSpawnedOn` would go; `machineTurn`
stays, because a spawn can be in flight on a superseded connection. Letting a lookup wait for the hooks
instead deadlocks a request that holds `machineTurn` against the reattach hook, which takes it too.

## Smaller reasons

- **The outbox never blocks and has no limit.** A send comes from an HTTP handler or from the read loop;
  blocking either would stall a browser request or every message behind it. Terminal output is bounded
  elsewhere, by pausing the PTY read on the Machine (`terminals.md`).
- **A superseded connection is silent.** When a Machine dials again, the older connection's frames are
  dropped before any handler and its disconnect hooks do not run: the Machine is still connected.
- **A write never takes a context that ends before the close.** The WebSocket library drops the TCP
  connection when the context of a write in flight is cancelled, which would turn a close code into a
  reset (`writeFramesUntil`).
