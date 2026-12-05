# Presence

- **Presence answers "is a shell running there", never "could one be".** A Project is present when at
  least one of its Terminals is bound to a connected Machine and its runtime is live
  (`projectsWithALiveShell`). An exited Terminal and a Terminal of an unreachable Machine do not count.
- **It is read from the live picture, not from the store.** Rows carry identity and layout only
  (`terminals.md`); a stored flag would be wrong after every crash.
- **It is part of the status poll** (`projects` in `api.StatusOut`), so the dot and the rest of the
  Inspector describe the same moment.
- **The dot also carries the Project's Agent State** (`agent-state.md`). Both are computed on the
  server; the SPA picks the glyph.
- **A reconnect rebuilds it.** The Outpost announces its running Terminals in `hello`; the reattach
  marks those alive again and releases the ones the Machine no longer has (`reattach.go` in
  `internal/terminalsocket`).
