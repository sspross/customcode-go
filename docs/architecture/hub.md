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
second step. Three bugs came from state that a connect hook was meant to set up:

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

The rule that follows: state a request reads is never seeded by a connect hook. It is read from the
connection, or keyed on the `*outposthub.Connection` value. A hook is for acting on a connect (send
`attach`, start a reconcile), and a test for this window registers a blocking `OnConnect` first.

## Smaller reasons

- **The outbox never blocks and has no limit.** A send comes from an HTTP handler or from the read loop;
  blocking either would stall a browser request or every message behind it. Terminal output is bounded
  elsewhere, by pausing the PTY read on the Machine (`terminals.md`).
- **A superseded connection is silent.** When a Machine dials again, the older connection's frames are
  dropped before any handler and its disconnect hooks do not run: the Machine is still connected.
- **A write never takes a context that ends before the close.** The WebSocket library drops the TCP
  connection when the context of a write in flight is cancelled, which would turn a close code into a
  reset (`writeFramesUntil`).
