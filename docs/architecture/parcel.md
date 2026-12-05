# Parcel

- **A Parcel does not ride the Outpost's connection.** The shell posts one multipart request straight
  at the server. The Machine's part ends when the request returns, so a Parcel stays collectable after
  the Machine goes dark, and the Outpost needs no code for it.
- **It is addressed by the terminal token alone** (`terminaltoken.Header`). The token resolves to a live
  Terminal and its Project; a token whose Terminal row is gone is refused like an unknown one. A
  session alone cannot upload: the upload is the agent's door, not the browser's.
- **Nothing is rendered.** A Parcel is downloaded as an attachment under a sanitized name, never
  shown inline, a Markdown one included. Content written on a Machine and rendered on customcode's
  origin would run with the user's session.
- **Spool and ledger live in memory and a directory that a restart clears** (`ledgerOf`). A Parcel is
  mail in transit, not an archive, and a restart is allowed to lose it.
- **A Parcel leaves by three doors**: the user dismisses it, it reaches `parcel.TTLSeconds`, or the
  count limit `parcel.MaxPendingCount` evicts the oldest. Collecting does not consume, because a
  download can fail after the server considers it sent.
- **The agent's side is a deploy-owned skill** (`customcode-parcel` under `internal/agentconfig/tree`),
  and a test runs the skill's own commands against the real route, so the words to the agent and the
  endpoint cannot drift apart.
