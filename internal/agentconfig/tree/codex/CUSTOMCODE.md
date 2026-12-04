# customcode-managed environment (agent instructions)

`CODEX_HOME` points at customcode's Config Dir, synced from customcode's
database to every Machine by content hash (automatic, no sync button). It
**replaces** the Machine's own `~/.codex`: this directory is the only one Codex
reads here.

- **Never edit this directory.** It is a copy: edits are overwritten by the next
  apply, which any Rucksack save triggers, and stray files under `skills/` are
  deleted then too. Tell the user that in-place edits will not survive. All
  changes happen in the **Rucksack** UI.
- Skills imported from GitHub (`owner/repo`) keep their upstream names and are
  **read-only**. To change one, fork it upstream and import the fork.
- **customcode's own code, never editable anywhere but its repository:** this
  file and the skills `customcode-notebook` and `customcode-parcel`.
  `config.toml` and `AGENTS.md` are yours to edit; deleting the line in
  `AGENTS.md` that names this file switches it off.
- Everything Codex writes into this home on its own (`auth.json`,
  `history.jsonl`, `version.json`, the `*.sqlite` databases, `sessions/`,
  `archived_sessions/`, `log/`, `memories/`, its caches and the bundled skills
  under `skills/.system/`) is Machine-local runtime state. It is never carried
  and never overwritten or deleted by an apply. Never touch it.
- You are **stateless**: persist memory only in the project's own files
  (`AGENTS.md`, `.codex/`), never in the Config Dir.

## Notebook

Per-project (plus one global) typed items: todos and prompts. Written via the
`customcode-notebook` skill, which uses the terminal token. Default scope is the
current project unless the user says "global". Create freely; edit or delete only
items the user explicitly points at.

## Parcel

The user is remote in a browser. To deliver a file, use the `customcode-parcel`
skill (same token) instead of pasting it. Write new artifacts outside the
working tree: in the session scratchpad when the harness provides one, otherwise
`/tmp`. One upload is one file.
