# What leaves your machines

customcode sends nothing to the project: no analytics, no crash reports, no update check.

## Outbound connections

Every connection the server and the Outpost open is in this table, each tied to a
feature you use. Both programs open connections through one gate that holds this list
and refuses every other address. A connection added in a later release is added here
and named in the changelog.

The table is generated from `internal/outbound`. Do not edit it by hand; run `make docs`.

<!-- outbound-list:start -->
| Feature | From | To | When |
| --- | --- | --- | --- |
| Skill import | server | `codeload.github.com` | when you import or update a skill source |
| Model-scoped weekly limit | Outpost | `api.anthropic.com` | while Claude Code runs on a Machine that holds a Claude Code login |
| Editor Tunnel | Outpost | `update.code.visualstudio.com`, `vscode.download.prss.microsoft.com` | when you enable the Editor Tunnel on a Machine that has no `code` CLI: one download of Microsoft's `code` CLI |
| Install and upgrade | install script | `github.com`, `release-assets.githubusercontent.com` | when you run the install command |
| Outpost to your own server | Outpost | your own server, at the URL the Outpost was enrolled with | always, while the Outpost runs |
<!-- outbound-list:end -->

All listed hosts are reached over HTTPS on port 443. The server opens the connections
in its rows, an Outpost opens the ones in its rows from the Machine it runs on, and
the install script runs where you start it.

## The browser

The page in your browser is served by your own server, and so is everything it is
built from: scripts, styles, fonts, icons and the terminal's WebAssembly module. None
of these files loads anything from another host.

A test over the built bundle keeps it that way. In a stylesheet, an image or a manifest
every URL of another host fails. In a script, a URL handed to a loader (`fetch`,
`import`, a WebSocket, a `src`) fails whatever the host, and a URL anywhere else fails
unless the test lists it as something the page only shows: a link you click (a GitHub
repository, the releases page), the text of a command you copy, or a name inside an
error message.

## Editor Tunnel

The Editor Tunnel is off until you enable it, per Machine. Enabling makes that
Machine's Outpost download Microsoft's `code` CLI from the hosts in the table, unless
`code` is already installed there, and asks you to log in with GitHub once. The page
states this beside the enable control, so you read it before the download starts.
Disabling removes the downloaded CLI, the service, the tunnel registration and the login.

## Model-scoped weekly limit

Claude Code hands its status line the 5-hour and the weekly limit, but not the weekly
limit of a single model. To show that one, the Outpost's status line command asks
Anthropic's usage endpoint, `https://api.anthropic.com/api/oauth/usage`, the endpoint
Claude Code's own `/usage` reads. This is the one place where a customcode program
talks to Anthropic.

- It happens only inside a customcode Terminal, only on a Machine whose Claude Code
  Config Dir holds a login file (`.credentials.json`) with a token that has not
  expired, and at most once every 5 minutes per Machine. On macOS Claude Code keeps
  its login in the Keychain, so there is no file, no request and no model-scoped limit.
- The request carries the access token of that login, as Claude Code's own requests
  to the same host do. The token is read from the file by the process that sends it.
  It is never written, never refreshed, never put on a command line and never sent to
  any other host: the gate refuses every address off the table, and the request
  follows no redirect.
- From the answer the Outpost keeps, per model, a label, a percentage and a reset
  time, in `claude-usage.json` under `~/.customcode/outpost` on the Machine, which
  `outpost uninstall` removes. Those numbers, and nothing else of the answer or the login, go to
  your own server with the next status line reports, for 30 minutes.

## Not covered by the table

- The Harness CLIs are third-party programs. They open their own connections, and the
  gate does not see them.
- Microsoft's `code` CLI is a third-party program too. On a Machine where you enabled
  the Editor Tunnel, the Outpost runs it for the login and to register the tunnel as
  a service of its own. From then on the CLI keeps its own connections: to GitHub for
  the device login and to Microsoft's tunnel relay, which carries your editor's
  traffic to the Machine. Disabling the tunnel, removing the Machine with its
  Outpost, or `outpost uninstall` removes the service, the registration, the login
  and the downloaded CLI. On every Machine that has a `code` CLI the Outpost also
  runs `code tunnel status` once a minute to read the tunnel's state.

This page is a stub. What a Machine sends to your own server and the Harness CLI
paragraph are written with the features they describe.
