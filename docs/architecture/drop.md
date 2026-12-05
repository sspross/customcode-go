# Drop

- **The bytes never ride the socket.** The server spools the file and announces it with `drop`; the
  Outpost fetches it with `client.Fetch` and answers with `drop_result`. A file on the socket would
  hold up terminal bytes behind it (`outpost-protocol.md`).
- **The filename is made by the server and inert** (`safename.Stamped`). The name ends up typed into a
  shell, so nothing the browser sent may reach it unchanged.
- **The path is typed, never entered.** The server writes the path and one space into the Terminal
  and no newline: the user or the agent decides what happens with it.
- **A result is taken only when it can be typed safely.** A `drop_result` whose path holds a control
  character settles as failed and is not typed.
- **The ledger and the spool are cleared at start.** A Drop is a hand-over, not storage: an entry
  settles or ages out (`droplimit.PendingTTLSeconds`, `droplimit.SettledTTLSeconds`).
- **The limits live in a package of their own** (`internal/droplimit`), because the SPA pins them by
  reading the Go source, and the server package would drag in more than a constant.
- **Files land in a flat directory outside any repository** (`filedrop.DefaultRemoteDirectory`, a
  setting), private to the user (`0600` in a `0700` directory): a dropped file must not show up in a
  `git status`.
- **The fetch route is unwrapped and looks the Machine up by its credential**
  (`workspace.MachineOfBearer`), and hands a file only to the Machine it was dropped for.
