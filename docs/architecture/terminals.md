# Terminals

- **A Terminal outlives its viewers and its Machine's connection.** The shell lives on the Machine; the
  server keeps a `terminal.Runtime` per Terminal id with the scrollback and the attached viewers. Rows
  in the store carry identity and layout only, so nothing live is ever read back from the database.
- **The runtime knows neither the hub nor the store.** It reaches a shell only through
  `terminal.RemotePTY`. That keeps the hard part (coalescing, backpressure, replay to a late viewer)
  testable with a fake and free of import cycles; `internal/terminalsocket` is where the hub, the store
  and the runtime meet.
- **Backpressure is a pause on the Machine, not a buffer on the server.** When a viewer falls behind,
  the runtime asks the Outpost to stop reading the PTY, so the shell blocks on its own output. The
  runtime never repeats a pause or a resume, because the Outpost holds one flag per shell, not a count.
- **Only the Machine a Terminal was spawned on can feed it.** `bindings` maps a Terminal to its Machine;
  output or an exit from any other Machine is dropped. A Terminal's Project can move to another
  Machine while a shell of the old one still runs.
- **Spawns and reattaches of one hub run one at a time** (`machineTurn`). A reconnect compares what the
  Machine announced with what the server believes; a spawn in the middle of that comparison is the
  first bug described in `hub.md`.
- **The terminal token is registered before the Outpost hears of the spawn.** A reporter in the new
  shell can post within milliseconds; registering after the `spawn` message would answer it 404.
  The token is an HMAC of the Terminal id under the server's secret, so it is the same after a restart
  and needs no table.
- **A refused viewer gets an HTTP status before the upgrade, not a close code.** A browser reports both
  as 1006 and the SPA reads no code, so a close code would add nothing.
- **A replay asks the browser nothing.** A late viewer gets the scrollback as bytes, and the terminal
  in the browser would answer every query in it a second time: the colour queries, and the status and
  cursor position queries (`ESC [ 5 n`, `ESC [ 6 n`) every Harness sends at start. The program that
  asked is no longer waiting, so the answer lands as stray text at whatever reads the PTY now, a shell
  prompt after the Harness ended. `replayStripped` therefore removes those queries, and OSC 8
  hyperlinks, from a replay only; live output keeps them. The OSC 7501 query stays in: the Outpost
  answers it, the browser never does.
- **The viewer is attached before its shell is requested.** Output that reached the server between
  the spawn and the attach would come to the viewer that caused the spawn as a replay, with the
  queries of the shell's first prompt stripped and never answered. `Runtime.Start` therefore requests
  no shell while no viewer is attached, which makes the other order fail at once instead of once in a
  thousand runs on a slow host.
- **Disconnected output is kept on the Machine**, in a ring buffer per Terminal, and replayed on
  `attach`. The server cannot buffer what never reached it.
