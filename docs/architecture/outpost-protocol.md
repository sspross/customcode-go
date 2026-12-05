# Outpost protocol

The protocol is internal. It carries no stability promise: the server and the Outpost ship from one
repository under one version number, the server offers every Outpost its own build, and nothing else
speaks this wire. The one exception is the part an older Outpost needs to upgrade itself, listed
under "Frozen for good" below.

## Why it is shaped this way

- **One outbound WebSocket per Machine, dialed by the Outpost.** A Machine needs no open port and the
  server no way in. Terminal bytes, control messages and every request for a bulk transfer ride it.
- **Control is JSON text, terminal bytes are binary.** A binary frame is four bytes of Terminal id and
  then the bytes (`wire.EncodeFrame`), so output is never escaped into JSON or parsed.
- **An unknown `type` and an unknown field are ignored** (`wire.Unknown`). The two ends are of different
  versions for the minutes an upgrade takes, and that must not close the socket. JSON that does not
  parse closes it (`wire.ErrMalformed`); a known type whose fields do not fit is logged and skipped
  (`wire.ErrInvalidMessage`).
- **A message is a file.** Each type is one file in `internal/wire` that registers itself, with a golden
  file under `internal/wire/testdata`. A test fails a type without a golden file, so the bytes on the
  wire change only where a diff shows it.
- **Bulk bytes never ride the socket.** A Config Dir tar, a dropped file and an Outpost build are each
  announced by a control message carrying a path under `/outpost/`, and the Outpost fetches that path
  itself (`client.Fetch`). A large transfer on the socket would hold up the terminal bytes behind it.
- **No acknowledgements.** A frame queued on a connection that dies is lost. What must survive a
  disconnect is restated after it: `hello` announces the Terminals, the Config Dir states and the
  Outpost build, and the server asks again for what it still wants.
- **One answer where nothing restates it.** A removed Machine has no row and no next `hello`, so the
  Outpost answers `uninstall` with `uninstall_started` before it tears itself down, and waits until the
  frame is written (`SendAndWaitUntilWritten`). The removal waits a few seconds for it
  (`uninstallAnswerWaitSeconds`), so the dialog can tell "uninstalling" from "did not answer".
- **No success message where the next report says it.** An upgrade succeeded when the next `hello` names
  the new build; a Config Dir apply is judged by the next `tools`, not by `sync_result`. One source of
  truth cannot disagree with itself.
- **A feature the Outpost may not know is withheld by version**, not negotiated: the server compares the
  Outpost's version with its own (`version.Same`) and sends no `sync` to an outdated one.

## Frozen for good

An Outpost of any older version can fetch and install the current one (spec, section 10). The Outposts
that rely on this are already installed and cannot be changed, so everything an older Outpost touches
between dialing and running the new build stays as the first release shipped it. The rest of the wire
may grow or, across a major version, change; this part may only gain optional fields.

The frozen bytes are the files in `internal/upgradefreeze` (directory `frozen/`). Its tests, and one in
`internal/outpostupgrade`, fail with a message that names this section. A failure is fixed by changing
the code back, never by changing a frozen file: a checksum test fails an edited, added or removed file.

What is frozen, in the order an older Outpost uses it:

1. **The dial.** A WebSocket at `/ws/outpost/` on an endpoint of the Outpost's config. A text frame is
   one JSON object with a `type`; a type or a field the reader does not know is ignored.
2. **Authentication.** The first frame is `hello` (`hello.json`). The server authenticates it by
   `credential` alone and reads `version`, `os`, `arch` and `sha256` to pick the build to offer. It
   requires no other field of an older Outpost. A refused `hello` is closed with `4401`. A connection
   replaced by a newer one of the same Machine is closed with `4409`, which an Outpost reads as
   "another Outpost took over this Machine" and answers by waiting 30 seconds before it dials again.
3. **The answer.** The first frame from the server is `hello_ok` (`hello_ok.json`) with `machine_id`,
   `name` and `server_version`.
4. **The offer.** `upgrade` (`upgrade.json`) with `url`, `sha256` and `version`. `url` is a path on the
   server that begins with one `/`; the server resolves the Machine's platform into it
   (`/outpost/bin/<os>-<arch>`, for `linux` and `darwin`, `amd64` and `arm64`), so an Outpost needs no
   naming rule. `sha256` is the lowercase hex SHA-256 of the bytes served there. An optional `retry`,
   added after the first release, marks an upgrade the user asked for: a current Outpost then tries a
   target again that it holds as failed, an older one ignores the field and answers with the failure.
5. **The download.** One `GET` of `url` on the endpoint the socket runs on, with
   `Authorization: Bearer <credential>` and nothing else. The answer is `200` with the build as the
   body, not a redirect: an Outpost reaches only the hosts of its endpoint list. The server may ignore
   the credential, as it does today; it can never ask for more than this request carries.
6. **The self-test.** The older Outpost runs the download as `outpost self-test`: that one argument,
   its own environment, a limit of 30 seconds. Exit code 0 means "this build runs on this Machine, swap
   it in". Any other exit code means "do not swap"; the last line of the output becomes the `error` of
   `upgrade_failed`. A build must therefore pass its self-test without a config, a login or a network.
7. **The handoff.** The older Outpost keeps its own binary beside the new one as `outpost.previous`,
   writes `upgrade.json` beside both (`pending_upgrade.json`: `state`, `version`, `sha256`,
   `swapped_at_unix_seconds`), renames the download over its binary and replaces its process with it,
   passing the same arguments (`run`) and environment. The new build reads the config the older one
   used, `~/.customcode/outpost/config.json` (`config.json`: `endpoints`, `credential`), finds the
   record naming its own hash, and has 120 seconds from the recorded swap to receive a `hello_ok`. Then
   it removes the record. Otherwise it writes the record back with `state` `failed`, renames
   `outpost.previous` over itself and starts that, which is the older build reading its own format.
8. **The report.** `upgrade_failed` (`upgrade_failed.json`) with `version`, `sha256` and `error`, sent by
   the Outpost when a step before the swap failed and after every `hello_ok` while it holds a failed
   target. There is no message for success: success is the next `hello` carrying the new `version` and
   `sha256`.

Adding to this part: a new field is optional for the reader and is left out by the writer when empty,
so the frozen bytes stay a valid message in both directions. A new requirement on an older Outpost is
not possible; it belongs behind the upgrade, in the part of the wire that may be withheld until the
Outpost is current.

A release that carries the upgrade can also be tested as a whole: `make test.frozen-upgrade` builds the
Outpost of the tag named by `FROZEN_OUTPOST_TAG` in the `Makefile`, runs it against this checkout's
server and waits for it to report this checkout's build. The variable names the tag of 0.1.0-rc.2, the first
release whose Outpost carries the upgrade, and is never moved forward.
