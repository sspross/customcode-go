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

## Programs the Outpost runs

The table above lists the connections customcode opens itself. The Outpost also starts
programs that are on the Machine: your shell, your `git`, your `gh`, the Harness CLIs,
Microsoft's `code` CLI. These are your programs or a third party's. What they connect
to is theirs, the gate does not see it, and it is not in the table above. This table
names every program the Outpost starts, and when.

The table is generated from `internal/startedprograms`. Do not edit it by hand; run
`make docs`. A test reads the Outpost's code and fails when a file starts a program
that no row here accounts for.

<!-- started-programs:start -->
| Feature | The Outpost runs | When | Connections of that program |
| --- | --- | --- | --- |
| Terminals | your login shell (`$SHELL -l`, or `/bin/sh -l` when `SHELL` is not set) | each time a Terminal is started | whatever you, and the programs you start in the Terminal, connect to |
| Harness discovery | your login shell once more, as `$SHELL -l -i -c`, to print its `PATH` | once per start of the Outpost, before the first program below is looked up | none by the command itself; your shell reads its startup files, as it does in a Terminal |
| Harness discovery | each Harness CLI and `gh` with its version flag: `claude --version`, `pi --version`, `opencode --version`, `codex --version`, `agy --version`, `gh --version` | each time the Outpost connects to your server and after each Config Dir apply, for each of these programs found on that `PATH` | the program's own, if it makes any for a version query |
| Repo status | `git`, with commands that only read: `rev-parse`, `symbolic-ref`, `remote get-url`, `diff`, `status`, `rev-list` | while your browser shows a Project of that Machine, about every 10 seconds, and when you press refresh | none: no command contacts a remote |
| Repo status, the pull-request part | `gh`: `gh auth status`, `gh pr view` and `gh api search/issues` | while your browser shows a Project whose `origin` remote is on `github.com`, about once a minute, and when you press refresh | GitHub, with your own `gh` login |
| OS updates | `apt-get -s upgrade`, a simulated upgrade that installs nothing | after each connect to your server and then every 5 minutes, on a Machine that has `apt-get` | none: the simulation reads the package lists already on the Machine |
| Editor Tunnel | Microsoft's `code` CLI: `code tunnel user login`, `service install`, `service uninstall`, `unregister`, `user logout` and `status` | the login and the service commands only when you enable, restart or disable the tunnel, or remove the Outpost after you enabled it; `code tunnel status` once a minute while the Outpost is connected, only on a Machine where you enabled the tunnel and until you disable it | GitHub for the device login and Microsoft's tunnel relay |
| Outpost as a service | `systemctl --user` and `loginctl` on Linux, `launchctl` on macOS | when you run `outpost install` or `outpost uninstall`, and when you remove a Machine together with its Outpost | none |
| Outpost upgrade | the downloaded Outpost build with `self-test`, which starts `/bin/sh` once to echo one line; then the running Outpost replaces itself with that build | when your server offers another Outpost build | none by these programs; the Outpost downloads the build from your own server |
| Telemetry | the Outpost binary itself, as a detached process: one to send a report, one to refresh the model-scoped weekly limit | when a Harness runs the status line command inside a customcode Terminal | the Outpost rows of the table above: your own server, and `api.anthropic.com` for the weekly limit |
<!-- started-programs:end -->

The Outpost runs as your user and starts these programs as your user, with the `PATH`
of your login shell. It hands no login and no token to `git`, `gh` or `code`: they use
what they hold themselves.

- **`gh`.** The pull-request part of repo status is your own `gh` asking GitHub with
  your own login: whether you are logged in, the pull request of the current branch,
  and the number of open pull requests and open issues of the repository. On a Machine
  without `gh` nothing is run. Where `gh` is not logged in, `gh auth status` says so
  and the other two queries are not made.
- **`code`.** On a Machine where you enabled the Editor Tunnel, the Outpost runs the
  CLI for the login and to register the tunnel as a service of its own. From then on
  the CLI keeps its own connections: to GitHub for the device login and to Microsoft's
  tunnel relay, which carries your editor's traffic to the Machine. Disabling the
  tunnel, removing the Machine with its Outpost, or `outpost uninstall` removes the
  service, the registration, the login and the downloaded CLI. `code tunnel status`
  reads the tunnel's state and runs only on a Machine where you enabled the tunnel,
  until you disable it; a `code` CLI of your own on a Machine without an enabled
  tunnel is never started.
- **The server** starts no program while it serves. One server command, which you run
  yourself, starts a network program already installed on that host. A test fails
  when any other part of the server starts a program.

## Harness CLIs

Claude Code, Pi, opencode, Codex and Antigravity are third-party programs. customcode
does not ship them, install them or update them. It looks for them on the Machine, and
you start them in a Terminal. Each one opens its own connections to its vendor, may
send its own telemetry and may update itself. The gate does not see any of that, and
no customcode setting controls it. Read the vendor's documentation for what a Harness
sends and how to turn it off; the settings file of each Harness is yours to edit in
the Rucksack.

customcode puts one settings file per Harness into a fresh Rucksack. This is all of
what those files set. None of it turns a Harness's telemetry or auto-update on or off.

The table is generated from the seeded files in `internal/agentconfig/tree`. Do not
edit it by hand; run `make docs`.

<!-- seeded-settings:start -->
| Harness | Seeded settings file | What the seed sets |
| --- | --- | --- |
| Claude Code | `settings.json` | `statusLine.command` = `"~/.customcode/outpost/outpost statusline --harness claude"`<br>`statusLine.refreshInterval` = `10`<br>`statusLine.type` = `"command"`<br>`tui` = `"default"` |
| Pi | `settings.json` | no key |
| opencode | `opencode.json` | `instructions` = `["~/.customcode/opencode/CUSTOMCODE.md"]` |
| Codex | `config.toml` | no key |
| Antigravity | `settings.json` | `statusLine.command` = `"~/.customcode/outpost/outpost statusline --harness antigravity"`<br>`statusLine.type` = `"command"` |
<!-- seeded-settings:end -->

- `statusLine` makes Claude Code and Antigravity run the Outpost's status line command.
  That command sends Telemetry to your own server and, for Claude Code, asks for the
  model-scoped weekly limit described above.
- `tui` keeps Claude Code on its default renderer.
- `instructions` makes opencode read customcode's instructions file from its Config Dir.

A seed is written once per Harness, and never over a file that is already there. After
that the file is yours: a later release does not write it again.

## What a Machine sends to your own server

The Outpost holds one WebSocket to your server and makes a few HTTPS requests to it.
Nothing in this section goes anywhere else.

When it enrolls, and each time it connects:

- the enroll token once, then the credential it got for it, with every connect and
  every download
- the Machine's hostname
- the Outpost's version, operating system, CPU architecture and the SHA-256 of its
  binary
- which Terminals it still holds, and the exit code of those that ended

While it is connected:

- Terminal output: every byte your shell and the programs in it print, and each
  Terminal's exit code
- the Agent State of each Terminal: none, idle, working or blocked
- the version of each Harness CLI and of `gh` found on the Machine, or that it was not
  found
- per Harness, the hash of the applied Config Dir or the error of the last apply
- repo status of a Project you have open: its absolute directory, branch, short commit
  id, default branch, the URL of the `origin` remote, counts of changed files, added
  and deleted lines, untracked files, commits ahead and behind; from `gh` the pull
  request's number, title, state, URL and check result, the counts of open pull
  requests and open issues, and `gh`'s error text when a query fails
- OS updates: the number of pending package upgrades, whether a reboot is needed and
  the names of the packages that asked for it
- Editor Tunnel state, including the one-time device code and its URL while a login is
  pending, and the error text of a failed step
- the result of each request the server made: a Terminal start, a Config Dir apply, a
  file drop (with the path the file was written to), a failed upgrade (with the error
  text)

From inside a Terminal, with that Terminal's token:

- Telemetry, sent by the Outpost's status line command when Claude Code or Antigravity
  runs it: the model name, the effort level, context use, the size of the context
  window, the 5-hour and weekly limits as percentages with reset times, the
  model-scoped weekly limits, and the hash of the applied Config Dir
- Parcels: files an agent uploads with the Parcel skill, when you ask it to send you one
- Notebook items an agent reads, writes or checks off

The server sends to the Machine: your keystrokes, the Config Dir of each Harness, the
env variables of a Project when a Terminal starts, files you drop, and Outpost builds.

## What stays on the Machine

Harness logins and credentials never leave the Machine. The Rucksack refuses to store
a path that a Harness keeps its login or its own state in, and the Outpost never reads
those files to send them. Two programs read a login, both on the Machine: the Harness
itself, and the Outpost's status line command, which sends Claude Code's access token
to Anthropic only, as described under "Model-scoped weekly limit".

Terminal output is the exception to keep in mind: what a program prints in a Terminal
reaches your server and your browser. A secret you print is sent like any other text.

## Without internet

- **The server** opens one connection of its own, skill import. With no internet on
  the server, importing and updating skill sources fails; Terminals, the Rucksack,
  enrolling a Machine and the Outpost upgrade work, because all of them run between
  your Machines and your server.
- **A Machine** that reaches your server but not the internet loses the download of
  the `code` CLI, and with it the Editor Tunnel, and the model-scoped weekly limit.
  The Harness CLIs need their own vendors, as they do without customcode.
