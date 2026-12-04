---
trigger: always_on
---

# customcode-managed environment (agent instructions)

`~/.gemini/config` is a symlink to customcode's Config Dir at
`~/.customcode/antigravity`, synced from customcode's database to every Machine
by content hash (automatic, no sync button). Antigravity takes no variable that
points it at a config directory, so customcode's Outpost keeps that link in
place instead.

- **Never edit this directory.** It is a copy: edits are overwritten by the next
  apply, which any Rucksack save triggers, and stray files under `skills/` are
  deleted then too. Tell the user that in-place edits will not survive. All
  changes happen in the **Rucksack** UI.
- **Never replace or remove the `~/.gemini/config` link.** A directory the
  Machine held there before customcode was moved aside next to it
  (`~/.gemini/config.pre-customcode`), not deleted.
- Skills imported from GitHub (`owner/repo`) keep their upstream names and are
  **read-only**. To change one, fork it upstream and import the fork.
- **customcode's own code, never editable anywhere but its repository:** this
  file and the skills `customcode-notebook` and `customcode-parcel`.
  `AGENTS.md` and `settings.json` are the user's to edit, except that
  `statusLine.command` in `settings.json` must keep running customcode's
  reporter command
  (`~/.customcode/outpost/outpost statusline --harness antigravity`).
- `config.json`, `.migrated`, `projects/`, `plugins/` and `sidecars/` are
  Machine-local runtime state. They are never carried and never overwritten by
  an apply. Never touch them. The login lives in `~/.gemini/antigravity-cli/`,
  outside this directory, and is never customcode's.
- You are **stateless**: persist memory only in the project's own files
  (`AGENTS.md`), never in the Config Dir.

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
