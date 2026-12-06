# Changelog

All notable changes to customcode are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Server and Outpost share
one version number.

Each section starts with its upgrade notes, when it has any. A new outbound connection
of the server or the Outpost is named in the section of the release that adds it.

During `0.x` a release may break something an earlier one did: the wire between server
and Outpost, a setting, a command or the data directory. Its upgrade notes name every
such break. A fixed vulnerability is listed under "Security" with its advisory.

The text of a GitHub release is that version's section of this file, unchanged. Only
the latest release is supported.

## [Unreleased]

### Upgrade notes

- There is no container image any more. A server that runs from
  `ghcr.io/sspross/customcode-go` gets no newer image: install the server with the
  install script on a Linux host with systemd and move the data directory out of the
  volume `customcode-data` into `/var/lib/customcode`, owned by the `customcode` user.

### Removed

- The container image of the server and the container try-out. The install script is
  the one supported way to install the server; the plain binary stays for manual
  installs.

### Fixed

- "Open a Terminal" and a pane's split wait while a Machine that just connected is
  still applying its config, and say so. Before, a click in those first moments was
  refused with an error, right after enrolling a Machine. A failed apply is named in
  the same place.
- A Machine enrolled from the command line (`customcode enroll-command`, or the install
  script's own enroll step) appears in a browser that is already open. Before, it
  showed only after a reload.
- The Outpost checks an Editor Tunnel's status at the first probe after an enable
  finished. Before, a probe due in that moment was skipped, and a tunnel that had
  already lost its relay showed as running until the next one.
- Stopping an Outpost that runs in the foreground ends an Editor Tunnel login that is
  still waiting. Before, the `code` process stayed until its 15 minute limit.
- The enroll command, in the dialog and from `customcode enroll-command`, fails when
  the install script cannot be downloaded, and runs nothing of a script that arrived
  in part. The `curl ... | sh` form exited 0 in both cases. An enroll command printed
  by an earlier version still works until its token expires.
- The status line reporter sends its report, and with it the terminal token, only to a
  server the Outpost on that Machine is enrolled at. A `CUSTOMCODE_URL` changed inside
  a Terminal to another address is ignored.
- Removing a Machine with "Also uninstall the Outpost" waits a few seconds for the
  Outpost to answer. The dialog says that it is uninstalling itself, or, when it did
  not answer, shows the command to run there. Before, a sent request read as done.
- `outpost uninstall` on Linux switches lingering off again when the install switched
  it on, leaves it alone when it was on before, and prints which it did. An Outpost
  installed before this release holds no record of that, so its lingering stays on.
- The Outpost runs `code tunnel status` only on a Machine where the Editor Tunnel was
  enabled, until it is disabled. Before, it ran once a minute on every Machine that
  had a `code` CLI.
- The login hints for Codex and Antigravity say "if this Machine has no browser"
  instead of stating it.
- The Inspector no longer tells a signed-out `gh` to run `gh auth login`. The one `gh`
  hint is the link to cli.github.com when `gh` is missing.
- The Upgrade button retries an Outpost build that failed before. The Outpost refused
  a failed build for good; that now holds for the automatic offer only. An Outpost
  older than this release still refuses and reports the failure.
- A failed Outpost upgrade is shown on the Machine page and in the Inspector with the
  Outpost's own error, until the upgrade is asked for again or succeeds.
- `customcode tailscale` shows what `tailscale serve` prints while it runs, stops it
  after two minutes and says what to do then. Before, a `serve` that printed a link
  and waited showed nothing and never returned. The install script names the command
  to run again.

### Added

- The install script uninstalls: `install.sh --uninstall` removes the Outpost of the
  user who runs it, the systemd unit with its drop-ins, the binary, the `customcode`
  user and the data directory. It lists what it removes and asks first; the default is
  no, and without a terminal it needs `--yes`.
- The user pages: `docs/install.md` (install script, plain binary, container, checking
  a download, the setup link, uninstall), `docs/network.md` (the three ways to reach
  the server, the URL, certificate files, changing the URL), `docs/machines.md`
  (enrolling, what the Outpost does and writes, the service, removing) and
  `docs/upgrading.md` (server and Outpost upgrades, the backup before a migration, no
  rollback).
- Release binaries of the server and the Outpost for Linux and macOS on amd64 and
  arm64, built reproducibly.
- Per release: a `SHA256SUMS` file over the binaries, a GitHub build attestation for
  each binary, a CycloneDX SBOM and a third-party notices file.
- The server hands out the Outpost: `GET /outpost/install.sh` and
  `GET /outpost/bin/<os>-<arch>` for Linux and macOS on amd64 and arm64, without a
  login. A release server carries the four Outpost builds of its own release. The
  install script downloads only from the URL it is given and puts the binary at
  `~/.customcode/outpost/outpost`.
- `outpost install --token <token> --url <url>`, which the install script runs: it
  exchanges the enroll token for the Machine's credential, writes
  `~/.customcode/outpost/config.json` readable by the user alone, and installs the
  Outpost as a systemd user unit with lingering (Linux) or a LaunchAgent (macOS). On a
  Machine with neither, the Machine is still enrolled and the command prints the one
  foreground command, `~/.customcode/outpost/outpost run`. The service restarts the
  Outpost after a failure and leaves it down after a clean exit.
- The server carries customcode's own Config Dir files (the Notebook and Parcel skills
  and one instructions file per Harness) and rewrites them in the store at every start.
  Each Harness's editable files are seeded once per database; a seeded settings file
  holds only the keys a customcode feature needs.
- A container image of the server for amd64 and arm64 at
  `ghcr.io/sspross/customcode-go`, holding the release binary and running as a
  non-root user, with its data in the volume `/var/lib/customcode`. Tags: the exact
  version, `major.minor` and `latest`; a pre-release gets its exact tag only.
- `docs/install.md` with the container try-out: one `docker run` with the port published
  to `127.0.0.1`, the setup link in the container log, enrolling a Machine over
  `localhost`, and how to remove it all.
- Login with the one account at `/accounts/login/`, a session cookie that outlives a
  server restart, and logout that ends the session on the server.
- The server binary carries the web interface and serves it at `/`; every script,
  stylesheet and icon comes from the server itself.
- The setup link printed by `customcode serve` stays the same across restarts until it
  is used; `customcode setup-link` replaces it.
- `customcode reset-password` prints a setup link for a lost password. The old password
  and the open sessions keep working until the link is used; using it replaces username
  and password and ends every session.
- `serve` answers over https when given a certificate file and a key file
  (`--tls-cert` / `CUSTOMCODE_TLS_CERT`, `--tls-key` / `CUSTOMCODE_TLS_KEY`). A replaced
  pair is picked up on the next connection without a restart; a pair that does not
  load keeps the earlier one and is logged. Without the two settings the server
  speaks plain http as before.
- `customcode tailscale` prints the `tailscale serve` line it would run, asks, runs it
  and stores this node's https name as the URL. Declining changes nothing; `--yes`
  skips the question. The server uses the new URL after a restart.
- A server install script for a Linux host with systemd, published with every release as
  `install.sh`: `curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh`.
  It downloads the server binary and `SHA256SUMS` from the release, stops on a checksum
  mismatch before any `sudo`, then names its three `sudo` actions and does them: the
  binary at `/usr/local/bin/customcode`, the system user `customcode` with the data
  directory `/var/lib/customcode`, and the systemd unit `customcode.service`. The server
  listens on loopback. On a host with Tailscale it offers `customcode tailscale`; it
  asks whether to enroll the host as the first Machine and runs the enroll command as
  the invoking user; it ends with the SSH forward line while the URL is unset and the
  setup link. Without a terminal it asks nothing and prints the commands. Running it
  again upgrades in place and keeps data and settings; `sh -s -- --version <version>`
  pins a release, and a pre-release is installed only that way. It connects to
  `github.com` and `release-assets.githubusercontent.com` only.
- Machines, Projects, their one Session and its Terminals are stored and served over
  the API: create, list, edit and delete, opening a Project, and saving its layout.
- The server accepts a Machine's Outpost on `/ws/outpost/`, authenticated by the
  credential from its enrollment. The Machine list shows whether a Machine is
  connected and its round-trip time. A second Outpost of the same Machine takes the
  connection over; an Outpost that leaves two pings unanswered is disconnected.
- Enrolling a Machine: adding one or re-enrolling it shows a one-time `curl | sh`
  built from the URL setting; its token works once, for 15 minutes. `customcode
  enroll-command` prints the same command from the server's shell (`--name`, default
  this host's name). While the URL is localhost the command is shown with a note that
  it works on this machine only. Re-enrolling replaces the Machine's credential.
- Changing the URL: the server sends its endpoint list to an Outpost on every connect,
  and the Outpost saves a changed list and dials it from the next connect. A Machine
  that was offline during the change keeps the old list; its row reads "re-enroll"
  until it is re-enrolled. `serve --outpost-url` / `CUSTOMCODE_OUTPOST_URL` is an
  advanced setting that gives the Outposts their own URL instead of the URL setting.
- A Terminal in the browser: opening one starts a login shell in the Project's
  directory on its Machine. Several tabs can view and type into the same Terminal,
  a closed tab leaves the shell running, and a tab opened later is shown what the
  shell printed meanwhile (the newest 1,000,000 bytes). A shell that ended or failed
  to start can be started again from the pane; deleting a Terminal or its Project
  ends its shell.
- The Rucksack's Config Dir in the browser: list, read, create, edit, delete and
  override the files carried onto every Machine, per Harness section. A row the server
  ships or a skill imported from a repository is read-only and says why.
- Skill import in the Rucksack: name a public GitHub repository as `owner/repo` and an
  optional ref, pick from the skills it publishes, and they land read-only in the
  shared section. Update mirrors the tracked ref (added, changed and deleted files, and
  a skill upstream no longer publishes is dropped); removing the source removes its
  skills. An import or update that would collide with files already stored is refused
  whole. New outbound connection of the server: one request to `codeload.github.com`
  per browse, import or update, at most 64 MiB, and only when you ask for it.
- Repo status in the Inspector: branch, uncommitted changes and the distance to the
  default branch of a Project's directory, read by the Outpost with `git` every 10
  seconds while the Project is on screen, plus the pull request of the branch and the
  open pull request and issue counts through `gh` every 60 seconds. A refresh button
  asks for both at once. Without `gh` on the Machine the github section shows one
  hint linking cli.github.com; nothing else warns about `gh`. On a Machine whose
  outdated Outpost does not answer, the section reads "upgrade the Outpost".
- A tip on a Machine with pending updates or a needed reboot. On a Machine with
  `apt-get` the Outpost counts the packages a simulated upgrade would install, without
  root and without refreshing the package lists, and reads the reboot marker file. A
  Machine with nothing to do, without `apt-get` or without a connection shows nothing.
- Drop: a file dropped or pasted onto a Terminal (25 MB at most) is written on that
  Terminal's Machine and its path is typed at the prompt, followed by a space and
  never by Enter. The Outpost fetches the file once from its own server with its
  credential; the file is readable by the Machine's user alone. The directory is
  `/tmp/customcode-drops`, changed with `--drop-dir` / `CUSTOMCODE_DROP_DIR` (`~` is
  the Machine's home directory). The server spools an upload under its data directory
  until the Machine fetched it.
- Parcel: an agent in a Terminal mails a file (100 MB at most) to the server with the
  Terminal's token, as the `customcode-parcel` skill describes, and the file waits in
  the Inspector of its Project to be downloaded or dismissed. A Parcel is kept for
  four hours and until the server restarts; at most 50 wait at once, the oldest goes
  first. The server spools Parcels under its data directory. A Markdown Parcel
  downloads as its `.md` source: the server renders no PDF.
- The server upgrades an older Outpost by itself while no Terminal runs on its
  Machine: when the Outpost connects and when the last running Terminal there
  closes. With Terminals running, the Upgrade button on the Machine row does it, and
  its confirmation names how many of them the server counts as running. An Outpost
  newer than the server is never moved down on its own, and a build an Outpost
  reported as failed is not sent to it again until the button is pressed or the
  server offers another build.
- Removing a connected Machine offers "Also uninstall the Outpost on this Machine",
  checked by default: the server sends the Outpost an `uninstall` message, and the
  Outpost removes its service, itself and what customcode wrote into the applied
  Config Dirs, as `outpost uninstall` does. Harness logins and Projects stay. The
  removal never waits for the Machine. For a Machine that is not connected the dialog
  shows the command to run there later.
- The Outpost upgrades itself when its server sends a build: it downloads the build
  from its own server, compares the SHA-256 the server sent, runs the build's
  `self-test`, keeps the running binary as `outpost.previous` and replaces its process
  in place, so the path `~/.customcode/outpost/outpost` and a Machine without a service
  both keep working. A new build that gets no answer from the server within two minutes
  puts the previous binary back and starts it. A build that failed is reported to the
  server and not tried again until the server offers another one.
- The Outpost applies a Config Dir its server sends, one per Harness under
  `~/.customcode/<harness>`: it writes the carried files, removes the files of a skill
  that is no longer carried, and writes the content hash last, so an interrupted apply
  is done again. It never overwrites or deletes a Machine-local path (a login, sessions,
  a database, Codex's built-in skills) and deletes only files an earlier apply wrote,
  which it lists in `.customcode-manifest.json` for `outpost uninstall`. A tar holding a
  link or a path outside the Config Dir is refused. An apply is tried three times; a
  failure is reported for that Harness alone and the other Harnesses still apply.
- Editor Tunnel on the Machine: when you enable it, the Outpost logs Microsoft's
  `code` CLI in with a GitHub device code, shown in the browser while the login waits,
  and registers the tunnel as a service that outlives the Outpost. Restart installs
  the service again; disable removes the service, the registration, the login and
  what customcode stored for them, and so does `outpost uninstall`. The Outpost
  reports the tunnel's state after every connect and every 60 seconds when it changed.
  New outbound connection of the Outpost: on a Machine without a `code` CLI, enabling
  downloads it once from `update.code.visualstudio.com`, which redirects to
  `vscode.download.prss.microsoft.com`. The CLI's own connections to GitHub and to
  Microsoft's tunnel relay are listed in `docs/what-leaves-your-machines.md`.
- The status line of Claude Code reports Telemetry: inside a Terminal,
  `outpost statusline --harness claude` posts model, effort, context use, both rate
  limit windows and the applied Config Dir hash to your own server and marks the line
  with `◧`. The post runs in a detached process with a 3 second limit, so the line
  prints at once when the server does not answer. Outside a Terminal nothing is sent.
- Claude Code's model-scoped weekly limit (the Fable limit) reaches the Inspector.
  The status line input lacks it, so on a Machine that holds a Claude Code login the
  reporter asks Anthropic's usage endpoint, `api.anthropic.com`, at most once every
  5 minutes, from a detached process inside a Terminal. This is the Outpost's outbound
  connection listed as "Model-scoped weekly limit" in
  `docs/what-leaves-your-machines.md`. The request carries the access token of the
  Machine-local login, which the reporter reads and never writes or refreshes. Your
  server receives the limit's label, percentage and reset time and nothing else. The
  numbers are kept in `~/.customcode/outpost` on the Machine and reported for 30 minutes.
- The status line of Antigravity reports Telemetry: inside a Terminal,
  `outpost statusline --harness antigravity` posts model, effort, context use with the
  size of the context window, the tightest of `agy`'s 5-hour quota windows, the tightest
  of its weekly ones and the applied Config Dir hash to your own server and marks the
  line with `◧`. Only these fields leave the Machine; the account email in `agy`'s
  payload never does. Outside a Terminal nothing is sent.

## [0.1.0-rc.2] - 2026-12-04

The second release candidate: the first one a server and its Machines can run on.

### Upgrade notes

- This is a pre-release. The install script installs it only when pinned,
  `sh -s -- --version 0.1.0-rc.2`, and the container image carries the tag
  `0.1.0-rc.2` only: there is no `latest` image and no latest release yet.
- Coming from `0.1.0-rc.1`: re-run the install command with that pin, or replace the
  binary. The first start of the new server migrates the database and copies it to
  `backups/` in the data directory before it does. The account, its password and the
  open sessions are kept.
- `0.1.0-rc.1` had no Machines, so there is no older Outpost to bring along. From this
  release on, a newer server upgrades the Outposts that connect to it.
- The repository is still private, so this release carries no build attestation.
  `SHA256SUMS`, the SBOM and the notices file are there.

### Added

- Release binaries of the server and the Outpost for Linux and macOS on amd64 and
  arm64, built reproducibly.
- Per release: a `SHA256SUMS` file over the binaries, a CycloneDX SBOM and a
  third-party notices file.
- The server hands out the Outpost: `GET /outpost/install.sh` and
  `GET /outpost/bin/<os>-<arch>` for Linux and macOS on amd64 and arm64, without a
  login. A release server carries the four Outpost builds of its own release. The
  install script downloads only from the URL it is given and puts the binary at
  `~/.customcode/outpost/outpost`.
- `outpost install --token <token> --url <url>`, which the install script runs: it
  exchanges the enroll token for the Machine's credential, writes
  `~/.customcode/outpost/config.json` readable by the user alone, and installs the
  Outpost as a systemd user unit with lingering (Linux) or a LaunchAgent (macOS). On a
  Machine with neither, the Machine is still enrolled and the command prints the one
  foreground command, `~/.customcode/outpost/outpost run`. The service restarts the
  Outpost after a failure and leaves it down after a clean exit.
- The server carries customcode's own Config Dir files (the Notebook and Parcel skills
  and one instructions file per Harness) and rewrites them in the store at every start.
  Each Harness's editable files are seeded once per database; a seeded settings file
  holds only the keys a customcode feature needs.
- A container image of the server for amd64 and arm64 at
  `ghcr.io/sspross/customcode-go`, holding the release binary and running as a
  non-root user, with its data in the volume `/var/lib/customcode`. Tags: the exact
  version, `major.minor` and `latest`; a pre-release gets its exact tag only.
- `docs/install.md` with the container try-out: one `docker run` with the port published
  to `127.0.0.1`, the setup link in the container log, enrolling a Machine over
  `localhost`, and how to remove it all.
- Login with the one account at `/accounts/login/`, a session cookie that outlives a
  server restart, and logout that ends the session on the server.
- The server binary carries the web interface and serves it at `/`; every script,
  stylesheet and icon comes from the server itself.
- The setup link printed by `customcode serve` stays the same across restarts until it
  is used; `customcode setup-link` replaces it.
- `customcode reset-password` prints a setup link for a lost password. The old password
  and the open sessions keep working until the link is used; using it replaces username
  and password and ends every session.
- `serve` answers over https when given a certificate file and a key file
  (`--tls-cert` / `CUSTOMCODE_TLS_CERT`, `--tls-key` / `CUSTOMCODE_TLS_KEY`). A replaced
  pair is picked up on the next connection without a restart; a pair that does not
  load keeps the earlier one and is logged. Without the two settings the server
  speaks plain http as before.
- `customcode tailscale` prints the `tailscale serve` line it would run, asks, runs it
  and stores this node's https name as the URL. Declining changes nothing; `--yes`
  skips the question. The server uses the new URL after a restart.
- A server install script for a Linux host with systemd, published with every release as
  `install.sh`: `curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh`.
  It downloads the server binary and `SHA256SUMS` from the release, stops on a checksum
  mismatch before any `sudo`, then names its three `sudo` actions and does them: the
  binary at `/usr/local/bin/customcode`, the system user `customcode` with the data
  directory `/var/lib/customcode`, and the systemd unit `customcode.service`. The server
  listens on loopback. On a host with Tailscale it offers `customcode tailscale`; it
  asks whether to enroll the host as the first Machine and runs the enroll command as
  the invoking user; it ends with the SSH forward line while the URL is unset and the
  setup link. Without a terminal it asks nothing and prints the commands. Running it
  again upgrades in place and keeps data and settings; `sh -s -- --version <version>`
  pins a release, and a pre-release is installed only that way. It connects to
  `github.com` and `release-assets.githubusercontent.com` only.
- Machines, Projects, their one Session and its Terminals are stored and served over
  the API: create, list, edit and delete, opening a Project, and saving its layout.
- The server accepts a Machine's Outpost on `/ws/outpost/`, authenticated by the
  credential from its enrollment. The Machine list shows whether a Machine is
  connected and its round-trip time. A second Outpost of the same Machine takes the
  connection over; an Outpost that leaves two pings unanswered is disconnected.
- Enrolling a Machine: adding one or re-enrolling it shows a one-time `curl | sh`
  built from the URL setting; its token works once, for 15 minutes. `customcode
  enroll-command` prints the same command from the server's shell (`--name`, default
  this host's name). While the URL is localhost the command is shown with a note that
  it works on this machine only. Re-enrolling replaces the Machine's credential.
- Changing the URL: the server sends its endpoint list to an Outpost on every connect,
  and the Outpost saves a changed list and dials it from the next connect. A Machine
  that was offline during the change keeps the old list; its row reads "re-enroll"
  until it is re-enrolled. `serve --outpost-url` / `CUSTOMCODE_OUTPOST_URL` is an
  advanced setting that gives the Outposts their own URL instead of the URL setting.
- A Terminal in the browser: opening one starts a login shell in the Project's
  directory on its Machine. Several tabs can view and type into the same Terminal,
  a closed tab leaves the shell running, and a tab opened later is shown what the
  shell printed meanwhile (the newest 1,000,000 bytes). A shell that ended or failed
  to start can be started again from the pane; deleting a Terminal or its Project
  ends its shell.
- The Rucksack's Config Dir in the browser: list, read, create, edit, delete and
  override the files carried onto every Machine, per Harness section. A row the server
  ships or a skill imported from a repository is read-only and says why.
- Skill import in the Rucksack: name a public GitHub repository as `owner/repo` and an
  optional ref, pick from the skills it publishes, and they land read-only in the
  shared section. Update mirrors the tracked ref (added, changed and deleted files, and
  a skill upstream no longer publishes is dropped); removing the source removes its
  skills. An import or update that would collide with files already stored is refused
  whole. New outbound connection of the server: one request to `codeload.github.com`
  per browse, import or update, at most 64 MiB, and only when you ask for it.
- Repo status in the Inspector: branch, uncommitted changes and the distance to the
  default branch of a Project's directory, read by the Outpost with `git` every 10
  seconds while the Project is on screen, plus the pull request of the branch and the
  open pull request and issue counts through `gh` every 60 seconds. A refresh button
  asks for both at once. Without `gh` on the Machine the github section shows one
  hint linking cli.github.com; nothing else warns about `gh`. On a Machine whose
  outdated Outpost does not answer, the section reads "upgrade the Outpost".
- A tip on a Machine with pending updates or a needed reboot. On a Machine with
  `apt-get` the Outpost counts the packages a simulated upgrade would install, without
  root and without refreshing the package lists, and reads the reboot marker file. A
  Machine with nothing to do, without `apt-get` or without a connection shows nothing.
- Drop: a file dropped or pasted onto a Terminal (25 MB at most) is written on that
  Terminal's Machine and its path is typed at the prompt, followed by a space and
  never by Enter. The Outpost fetches the file once from its own server with its
  credential; the file is readable by the Machine's user alone. The directory is
  `/tmp/customcode-drops`, changed with `--drop-dir` / `CUSTOMCODE_DROP_DIR` (`~` is
  the Machine's home directory). The server spools an upload under its data directory
  until the Machine fetched it.
- Parcel: an agent in a Terminal mails a file (100 MB at most) to the server with the
  Terminal's token, as the `customcode-parcel` skill describes, and the file waits in
  the Inspector of its Project to be downloaded or dismissed. A Parcel is kept for
  four hours and until the server restarts; at most 50 wait at once, the oldest goes
  first. The server spools Parcels under its data directory. A Markdown Parcel
  downloads as its `.md` source: the server renders no PDF.
- The server upgrades an older Outpost by itself while no Terminal runs on its
  Machine: when the Outpost connects and when the last running Terminal there
  closes. With Terminals running, the Upgrade button on the Machine row does it, and
  its confirmation names how many of them the server counts as running. An Outpost
  newer than the server is never moved down on its own, and a build an Outpost
  reported as failed is not sent to it again until the button is pressed or the
  server offers another build.
- Removing a connected Machine offers "Also uninstall the Outpost on this Machine",
  checked by default: the server sends the Outpost an `uninstall` message, and the
  Outpost removes its service, itself and what customcode wrote into the applied
  Config Dirs, as `outpost uninstall` does. Harness logins and Projects stay. The
  removal never waits for the Machine. For a Machine that is not connected the dialog
  shows the command to run there later.
- The Outpost upgrades itself when its server sends a build: it downloads the build
  from its own server, compares the SHA-256 the server sent, runs the build's
  `self-test`, keeps the running binary as `outpost.previous` and replaces its process
  in place, so the path `~/.customcode/outpost/outpost` and a Machine without a service
  both keep working. A new build that gets no answer from the server within two minutes
  puts the previous binary back and starts it. A build that failed is reported to the
  server and not tried again until the server offers another one.
- The Outpost applies a Config Dir its server sends, one per Harness under
  `~/.customcode/<harness>`: it writes the carried files, removes the files of a skill
  that is no longer carried, and writes the content hash last, so an interrupted apply
  is done again. It never overwrites or deletes a Machine-local path (a login, sessions,
  a database, Codex's built-in skills) and deletes only files an earlier apply wrote,
  which it lists in `.customcode-manifest.json` for `outpost uninstall`. A tar holding a
  link or a path outside the Config Dir is refused. An apply is tried three times; a
  failure is reported for that Harness alone and the other Harnesses still apply.
- Editor Tunnel on the Machine: when you enable it, the Outpost logs Microsoft's
  `code` CLI in with a GitHub device code, shown in the browser while the login waits,
  and registers the tunnel as a service that outlives the Outpost. Restart installs
  the service again; disable removes the service, the registration, the login and
  what customcode stored for them, and so does `outpost uninstall`. The Outpost
  reports the tunnel's state after every connect and every 60 seconds when it changed.
  New outbound connection of the Outpost: on a Machine without a `code` CLI, enabling
  downloads it once from `update.code.visualstudio.com`, which redirects to
  `vscode.download.prss.microsoft.com`. The CLI's own connections to GitHub and to
  Microsoft's tunnel relay are listed in `docs/what-leaves-your-machines.md`.
- The status line of Claude Code reports Telemetry: inside a Terminal,
  `outpost statusline --harness claude` posts model, effort, context use, both rate
  limit windows and the applied Config Dir hash to your own server and marks the line
  with `◧`. The post runs in a detached process with a 3 second limit, so the line
  prints at once when the server does not answer. Outside a Terminal nothing is sent.
- The status line of Antigravity reports Telemetry: inside a Terminal,
  `outpost statusline --harness antigravity` posts model, effort, context use with the
  size of the context window, the tightest of `agy`'s 5-hour quota windows, the tightest
  of its weekly ones and the applied Config Dir hash to your own server and marks the
  line with `◧`. Only these fields leave the Machine; the account email in `agy`'s
  payload never does. Outside a Terminal nothing is sent.
- Claude Code's model-scoped weekly limit (the Fable limit) reaches the Inspector.
  The status line input lacks it, so on a Machine that holds a Claude Code login the
  reporter asks Anthropic's usage endpoint, `api.anthropic.com`, at most once every
  5 minutes, from a detached process inside a Terminal. This is the Outpost's outbound
  connection listed as "Model-scoped weekly limit" in
  `docs/what-leaves-your-machines.md`. The request carries the access token of the
  Machine-local login, which the reporter reads and never writes or refreshes. Your
  server receives the limit's label, percentage and reset time and nothing else. The
  numbers are kept in `~/.customcode/outpost` on the Machine and reported for 30 minutes.

## [0.1.0-rc.1] - 2026-12-04

A rehearsal of the release pipeline. It is not meant to be installed.

### Added

- Release binaries of the server and the Outpost for Linux and macOS on amd64 and
  arm64, built reproducibly.
- A `SHA256SUMS` file over the binaries, a CycloneDX SBOM and a third-party notices
  file.
- A container image of the server for amd64 and arm64 at
  `ghcr.io/sspross/customcode-go`, tagged `0.1.0-rc.1`.
