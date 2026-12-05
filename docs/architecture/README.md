# Architecture notes

Why each mechanism is shaped the way it is, one file per area. These are reasons, not a tour of the code:
what a package exports is read from the package, and the rules a change must follow are in `AGENTS.md`.
A decision with a rejected alternative is an ADR under `docs/adr`.

A name in backticks on these pages must exist in the repository. `architecture_docs_test.go` in
`internal/repocheck` fails a page that names a path, a file or an identifier nothing spells any more, so
a rename either updates the page or fails the build.

| Page | Area |
| --- | --- |
| `server-composition.md` | The registries a feature plugs into |
| `hub.md` | The connected Machines on the server |
| `terminals.md` | A Terminal's live half and its browser socket |
| `outpost-protocol.md` | The wire between server and Outpost, and its frozen part |
| `outpost.md` | The Outpost on a Machine: upgrade, restart, uninstall |
| `config-dir.md` | The Config Dir from the store to a Machine |
| `telemetry.md` | The status line reporter |
| `outbound.md` | The outbound gate |
| `builds.md` | Build tags and what a binary embeds |
| `store.md` | The database and its migrations |
| `enrollment.md` | Enrolling a Machine: token, credential, the command |
| `presence.md` | Whether a Project has a shell running |
| `agent-state.md` | What an agent reports about itself |
| `env-variables.md` | Env variables per Project and the spawn environment |
| `drop.md` | A file from the browser into a Terminal |
| `parcel.md` | A file from a Machine to the browser |
| `notebook.md` | Todos and prompts for the user and the agent |
| `repo-status.md` | The git and GitHub reading of a Project |
| `os-updates.md` | The pending-updates warning of a Machine |
| `editor-tunnel.md` | The VS Code tunnel of a Machine |
| `spa.md` | The browser application and its rules |
