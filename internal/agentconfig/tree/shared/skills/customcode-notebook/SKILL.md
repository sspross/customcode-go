---
name: customcode-notebook
description: Use when the user wants to save, list, or check off a todo or prompt in their customcode notebook — e.g. "add this as a todo to my notebook", "save this prompt", "what's on my notebook", "mark that todo done". Works only inside a customcode terminal; writes items to the current project's notebook (or the user's global notebook) over the terminal-token API.
---

# customcode notebook

The **Notebook** is customcode's per-project (and per-user global) list of typed
items an agent can read and write from a terminal: **todos** and **prompts**.
This skill lets you create, list, update, toggle, and delete those
items on the user's behalf.

## 1. Confirm this is a customcode terminal (required first step)

The notebook API is reachable only from a terminal customcode spawned. Both of
these environment variables must be set:

- `CUSTOMCODE_URL` — the base URL of the customcode server.
- `CUSTOMCODE_TERMINAL_ID` — this terminal's token, which the server resolves to
  the current session and project.

Check them before doing anything else:

```sh
if [ -z "$CUSTOMCODE_URL" ] || [ -z "$CUSTOMCODE_TERMINAL_ID" ]; then
  echo "Not a customcode terminal (CUSTOMCODE_URL / CUSTOMCODE_TERMINAL_ID unset)."
fi
```

If either is unset, tell the user this isn't a customcode terminal and that the
notebook is unavailable here, then stop — do not attempt any request.

## 2. How the API works

Every call goes to `$CUSTOMCODE_URL/api/notebook` and carries the terminal token
on the `X-Customcode-Terminal` header (the same transport as telemetry). The
server resolves the terminal to its session and project automatically, so calls
target **the current project's notebook by default** — you never pass a project
id. Add `scope=global` to target the user's personal notebook instead.

Each item is JSON: `id`, `type`, `title`, `body`, `done`, `project_id`,
`created_at`, `updated_at`.

### Item types

- **todo** — an actionable item with a `done` state. Toggle it done/undone as the
  user completes it.
- **prompt** — reusable prompt text the user can later insert into a terminal from
  the customcode UI. Put the prompt itself in `body`; give it a short `title`.

### Scope

- **default (no `scope`)** — the current project's notebook: items tied to the
  project this terminal belongs to.
- **`scope=global`** — the user's personal notebook, which appears in every
  project. Use it only when the user says the item is general / not project-specific
  ("save this to my global notebook", "for all my projects").

## 3. Operations

List items in the current project's notebook:

```sh
curl -s -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  "$CUSTOMCODE_URL/api/notebook"
```

List the global notebook:

```sh
curl -s -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  "$CUSTOMCODE_URL/api/notebook?scope=global"
```

Create a todo in the current project:

```sh
curl -s -X POST -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  -H "Content-Type: application/json" \
  -d '{"type": "todo", "title": "Fix the flaky login test"}' \
  "$CUSTOMCODE_URL/api/notebook"
```

Create a reusable prompt in the user's global notebook:

```sh
curl -s -X POST -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  -H "Content-Type: application/json" \
  -d '{"type": "prompt", "title": "Review PR", "body": "Review the open PR for correctness, tests, and style.", "scope": "global"}' \
  "$CUSTOMCODE_URL/api/notebook"
```

Fully replace an item's type, title, and body (`{id}` is the item's `id`):

```sh
curl -s -X PUT -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  -H "Content-Type: application/json" \
  -d '{"type": "todo", "title": "Fix the flaky login test", "body": "seen on CI, see run #4821"}' \
  "$CUSTOMCODE_URL/api/notebook/{id}"
```

Toggle a todo's done state:

```sh
curl -s -X POST -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  "$CUSTOMCODE_URL/api/notebook/{id}/toggle-done"
```

Delete an item (returns `204`, no body):

```sh
curl -s -X DELETE -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  "$CUSTOMCODE_URL/api/notebook/{id}"
```

## 4. How to behave

- **Create freely** when the user asks — a todo or prompt is cheap and the
  user explicitly wants it saved.
- **Update or delete only the specific item the user points at.** Confirm which
  item they mean (list first if unsure and match by title/id). Never bulk-edit,
  re-title, reorganize, or "clean up" the notebook on your own initiative.
- **Never delete or overwrite an item the user didn't name.** When in doubt, list
  the notebook and ask which item they mean rather than guessing.
- Pick the type that matches intent: an actionable thing is a **todo**,
  reusable prompt text is a **prompt**.
- Default to the current project's notebook; use `scope=global` only when the user
  says the item is not project-specific.
