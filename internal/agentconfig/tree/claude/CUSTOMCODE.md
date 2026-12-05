# customcode-managed environment (agent instructions)

`CLAUDE_CONFIG_DIR` = customcode's Config Dir, synced from its DB to every
Machine by content hash (auto, no sync button).

- **Never edit this dir** — it's a copy; edits are overwritten by the next
  apply, which any Rucksack save triggers, and stray files under `skills/` are
  deleted then too. Warn users that in-place edits won't survive. All changes
  happen in the **Rucksack** UI.
- Skills imported from GitHub (`owner/repo`) keep upstream names, are
  **read-only** — to change one, fork upstream and import the fork.
- **customcode's own code — never editable anywhere but its repo:** this file
  and the skills `customcode-notebook` + `customcode-parcel`. `settings.json`
  is user-editable EXCEPT `statusLine.command` must keep running customcode's
  reporter command (`~/.customcode/outpost/outpost statusline --harness claude`).
- `.credentials.json` is Machine-local runtime state — never touch.
- Claude Code's built-in memory (`projects/<project>/memory/`) is the one thing
  you may write here. It is Machine-local runtime state: an apply never
  overwrites or deletes it, and it is never carried to another Machine or
  backed up. Save there only what may stay on this Machine. A fact every
  Machine needs belongs in the project's own files (`CLAUDE.md`, `.claude/`).

## Notebook
Per-project (plus one global) typed items — todos and prompts — written via
the `customcode-notebook` skill (uses terminal token). Default scope: current
project unless user says "global". Create freely; edit/delete only items the
user explicitly points at.

## Parcel
User is remote in a browser. To deliver a file, use the `customcode-parcel`
skill (same token) instead of pasting. Write new artifacts outside the working
tree: in the session scratchpad when the harness provides one, otherwise
`/tmp`. One upload = one file.
