---
name: customcode-parcel
description: Use when the user wants a file from this machine sent to them in customcode — e.g. "send me that file", "mail me the build log", "I want to download that", "put the report somewhere I can grab it", "can you get that CSV to me". Works only inside a customcode terminal; uploads the file with one multipart POST per file over the terminal-token API, and the user collects it in the browser.
---

# customcode parcel

A **Parcel** is a file you mail home from this machine so the user can collect it
in their browser — the mirror of a file drop, which travels the other way. The
user is looking at customcode on some other device; the shell you are in is on a
machine they may have no other way to reach. When they ask for a file, this is
how it gets to them.

Two steps, always in this order: **make sure the file exists on disk**, then
**upload it**.

## 1. Confirm this is a customcode terminal (required first step)

The parcel API is reachable only from a terminal customcode spawned. Both of
these environment variables must be set:

- `CUSTOMCODE_URL` — the base URL of the customcode server.
- `CUSTOMCODE_TERMINAL_ID` — this terminal's token, which the server resolves to
  the terminal you are in and, through it, to the project the parcel belongs to.

Check them before doing anything else:

```sh
if [ -z "$CUSTOMCODE_URL" ] || [ -z "$CUSTOMCODE_TERMINAL_ID" ]; then
  echo "Not a customcode terminal (CUSTOMCODE_URL / CUSTOMCODE_TERMINAL_ID unset)."
fi
```

If either is unset, **this skill does not fire**. Do not attempt the upload and
do not report an error — there is nothing broken. Just tell the user the file's
path on disk and let them take it from there. Outside customcode, mailing a file
home is not a thing that exists.

## 2. Make sure the file exists on disk

You can only mail a file that is already a file. So:

- **Sending something that already exists** — any readable path is fine: a build
  log, a test report, a screenshot, a file in the repo. Send it where it is;
  never copy it somewhere else first.
- **Producing something new** — write it **outside the working tree** unless the
  user asked for it somewhere specific: in the session scratchpad directory
  when the harness provides one, otherwise in **`/tmp`**. A diff, an export, a
  summary, a chart you generated for them is an artifact for the user, not
  content for the repo, and it must not land in their working tree. Name it
  `<something-descriptive>.<ext>`: the name you choose is the name they will
  see.

Give it a name that will make sense in a browser download list a day later
(`api-coverage-2026-08-05.csv`, not `out.csv`).

## 3. Mail it home

One file, one multipart `POST` to `$CUSTOMCODE_URL/api/parcels`, with the
terminal token on the `X-Customcode-Terminal` header (the same transport as
telemetry and the notebook). The file goes in a form field named exactly
**`file`**:

```sh
curl -sS -X POST \
  -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  -F "file=@/tmp/build.log" \
  "$CUSTOMCODE_URL/api/parcels"
```

To see the status code alongside the body (useful when you need to tell success
from refusal without guessing):

```sh
curl -sS -w '\n%{http_code}\n' -X POST \
  -H "X-Customcode-Terminal: $CUSTOMCODE_TERMINAL_ID" \
  -F "file=@/tmp/build.log" \
  "$CUSTOMCODE_URL/api/parcels"
```

**One file per request.** There is no multi-file upload: three files are three
POSTs. If the user wants a whole directory, `tar`/`zip` it first (a new artifact,
so it goes where section 2 says) and mail the one archive.

Nothing is left behind on the server's side to wait for — when the request
returns 201, the parcel is already collectable.

## 4. What the server answers

**201** — accepted. The body is JSON:

```json
{"parcel_id": "…", "filename": "build.log", "size_bytes": 10240}
```

`filename` is the **sanitized** name customcode will serve it under, which may
differ from the name you sent. Confirm acceptance in the chat using *that* name,
and tell the user it is waiting for them to collect in customcode in the browser
(parcels ride the app's status poll, so it appears on its own — nothing to
refresh).

**403** — the request carried no live terminal token. The token is absent,
unknown, or from a previous spawn. Re-read `CUSTOMCODE_TERMINAL_ID` from this
shell's environment rather than reusing one from earlier in the conversation.

**413** — the file is over the per-file parcel limit, and the response body names
the limit. Say so; do not retry the same file. Options worth offering: send a
smaller slice (the tail of a log, the failing test's output), or split/compress
the artifact and mail the parts as separate parcels.

## 5. How to behave

- **Relay the server's response body verbatim on failure.** Whatever the 403 or
  413 says is what the user needs to read. Never paraphrase it into something
  softer, never invent a cause, and never report a parcel as sent when the
  request did not return 201.
- **Confirm every success in the chat** with the sanitized `filename` from the
  response, so the user knows what to look for.
- **Mail only what the user asked for.** A parcel is theirs to collect, not a
  place to push files you think might be useful — one request, one file, no
  extras alongside it.
- **Never mail a secret.** `.env` files, credentials, tokens, private keys: say
  what is in the file and ask first, even when the user's request would sweep it
  up.
- **Do not clean up after yourself mid-task.** Leave the artifact where it is:
  deleting it makes a re-send impossible.
