# Spec: public-ready customcode (Go rebuild)

The one document the rebuild starts from. It gathers every decision of the map [Map: public-ready customcode](https://github.com/sspross/customcode/issues/355). Where two tickets disagreed, the resolved reading is stated here and listed under "Contradictions resolved". The tickets hold the reasons and the rejected alternatives; they are linked by name under "Sources".

## 1. Goal

A public, open-source customcode that one developer installs for themselves: one command on the server, one command per Machine, first Terminal within minutes. Every choice was judged on two things only: ease of use for a stranger, and trust (a verifiable install, and trust in the project).

## 2. Baseline

- The product's behaviour is today's, as described by `GLOSSARY.md` and `docs/architecture/` of the Python repository at commit `bbb1783`, except where this spec says otherwise.
- The domain vocabulary stays: Machine, Outpost, Project, Session, Terminal, Config Dir, Rucksack, Harness, Drop, Parcel, Notebook, Telemetry, Presence, Editor Tunnel.
- The defining constraint stays: shells never run on the server. Each Machine's Outpost dials home over one outbound WebSocket and owns that Machine's PTYs. No ssh, no inbound reach to a Machine.
- All five Harnesses stay: Claude Code, Pi, opencode, Codex, Antigravity.
- The React SPA, the deploy-owned files and the agent docs are carried over as plain new commits. The server and the Outpost are written new.

## 3. Scope limits

Stated openly in the README and on the promo site ("not for you if"):

- One developer. No teams, no second user, no permissions.
- Private network only. Exposing the server to the public internet is not supported and not designed for; passkeys, 2FA and rate limits are out.
- No hosted service.
- Server on Linux (Docker covers macOS). Outposts on Linux and macOS. No native Windows; WSL counts as Linux.
- Not part of the rebuild: building the promo site.

## 4. Positioning

- **Category:** self-hosted web workspace for coding agents on your own machines.
- **Tagline:** "Many machines, one setup."
- **Sentence** (structure locked, wording may be polished): "customcode is a self-hosted web app that runs your coding agents in real terminals on all your machines, and carries one setup (config, skills, env variables) to every one of them."
- **Stance:** terminal-first. The real CLI in a real terminal, unwrapped.
- **Words for strangers:** Rucksack, Outpost and Machine stay as product names, each explained once. In the pitch a Harness is a "coding agent CLI" and the Config Dir is "config". The glossary keeps the precise terms.
- **Comparison:** by approach, no named competitors, no matrix. One line on top: none of them carries your setup to every Machine. Four points: the real CLI unwrapped (vs chat apps), any browser and nothing to install on the device you work from (vs native apps and TUI multiplexers), Machines dial out with no ssh keys and no open ports (vs ssh-based tools), your own server with no third party in the path (vs hosted relays).

## 5. Distribution

### 5.1 Language and binaries

- Go, no cgo, a cgo-free SQLite. All four targets (Linux and macOS, amd64 and arm64) build from one runner.
- Two binaries:
  - **Server** (`customcode`): holds the SPA, SQLite and the migrations, and carries and serves the four Outpost builds.
  - **Outpost**: separate and small, so less code runs on a Machine.
- No Python on a Machine or on the server.
- No package managers (deb, rpm, Homebrew) in the first version.

### 5.2 Server artifacts

| Artifact | For |
| --- | --- |
| `curl \| sh` install script | The always-on Linux box. Verifies the checksum, creates a system user and a systemd service. Also the upgrade command. Takes an optional version to pin. |
| Plain release binary | Manual installs; the Linux try-out without Docker. |
| Container image of the same binary | The laptop try-out (macOS and Linux) and container hosts. Runs as a non-root user. Tags: exact version, `major.minor`, `latest`. |

### 5.3 Machine artifact

- One `curl | sh` from the user's own server, which hands out the Outpost binary. Nothing is downloaded from outside that server.
- The Outpost builds are also release files with public checksums, so what a server hands out can be compared with the release.

### 5.4 Verification per release

- A checksums file (checked by the install script).
- GitHub build attestation.
- Reproducible builds with a documented rebuild recipe.
- An SBOM and a generated third-party notices file.
- No GPG or cosign key.

### 5.5 Licence

- Apache-2.0 for everything: server, Outpost, deploy-owned files, docs.
- `NOTICE` carries `Copyright 2026 The customcode authors`. No personal name. No CLA.
- Dependencies: MIT, BSD, Apache-2.0, ISC and MPL-2.0 only, enforced by a CI check. GPL, LGPL and AGPL are refused.

## 6. Server

### 6.1 Process and data

- One process, SQLite, no other service.
- Under the install script: binary in `/usr/local/bin`, an unprivileged `customcode` system user, data in `/var/lib/customcode`, a systemd unit.
- Plain binary: one data directory given by a flag. Container: one named volume, `customcode-data`.
- The server writes nothing to a home directory.

### 6.2 Network

- Binds `127.0.0.1` by default. Anything wider is a deliberate step.
- Three supported and documented ways to reach it:

| Way | For | Certificate | Phone | Outposts on other Machines |
| --- | --- | --- | --- | --- |
| localhost or SSH forward | try-out | not needed | no | no (same machine only) |
| The host's Tailscale through `tailscale serve` | recommended for the always-on box | built in | yes | yes |
| Own domain plus a DNS-01 certificate | any other private network (WireGuard, LAN, NetBird, ZeroTier) | from the user's ACME client | yes | yes |

- Not supported: a private CA, self-signed certificates, embedded Tailscale (`tsnet`), built-in ACME, Headscale-specific docs.
- **URL:** one explicit setting, used for the Origin check and the enroll command, shared by the browser and the Outposts. Unset means `http://localhost:<port>`. `localhost` and `127.0.0.1` are always accepted on top of the setting. A separate Outpost endpoint is an advanced setting, documented but outside the install path.
- **TLS:** plain http behind a terminator, or https from a certificate file and a key file the server is given and reloads on change.
- **Tailscale:** one customcode command runs `tailscale serve` and sets the URL. It shows what it will run first.
- **Plain http on a private address:** allowed, not recommended. The UI shows a permanent notice that copy is unavailable and why. The server still starts.
- **Changing the URL:** the server sends its current endpoint list to every Outpost on each connect and the Outpost saves it. A Machine that was offline during the change must be re-enrolled; its row says so.
- Product texts (startup checks, errors, UI hints) name no network product. Tailscale is named only on the network docs page.

### 6.3 Account

- Login is always required. No open mode.
- Exactly one account: username and password. No email, no recovery mail, no user management UI. A long-lived session cookie.
- **Setup link** (new domain term): a one-time link that creates the account. It does not expire. Until it is used nobody can log in.
- `customcode setup-link` prints a new link and invalidates the old one.
- `customcode reset-password` resets a lost password by printing a new setup link.

### 6.4 Database

- Migrations are embedded, forward-only, and run at server start. Any older version upgrades directly to any newer one.
- Before a migration actually runs, the SQLite file is copied to a backup named after the old version. The last three backups are kept.
- A failed migration leaves the database untouched (one transaction) and the server stops with the error.
- A server that finds a database newer than itself refuses to start.

## 7. First run

### 7.1 Always-on Linux box

1. The user runs the `curl | sh` install.
2. The script verifies the checksum, shows the three things it needs `sudo` for (binary, system user with data directory, systemd unit) and does them.
3. The server starts on loopback with the URL unset and no account.
4. If Tailscale is found on the host, the script offers to run the Tailscale command, showing it first.
5. The script asks "Enroll this host as your first Machine? [Y/n]". On yes it calls `customcode enroll-command` and runs the printed `curl | sh` as the invoking user, so shells run as the human user and the server stays unprivileged. Without a TTY the step is skipped and the command is printed.
6. The script prints the SSH forward line (while the URL is unset) and the setup link.
7. The user opens the setup link and picks a username and password.
8. The empty states of the real UI name one next action at a time: "Enroll a Machine", "Add a Project", "Open a Terminal". No wizard.
9. With no Harness CLI on the Machine, the Terminal opens as a plain shell. The Machine row says "no Harness found" and links to the per-Harness table. customcode never installs a Harness CLI.

The install never exposes the server without being asked.

### 7.2 Container

- The setup link is printed in the container log on first start.
- The container cannot enroll its host. The user enrolls a Machine from the enroll dialog.

### 7.3 Laptop try-out

- One `docker run`, the same on macOS and Linux, port bound to `127.0.0.1`. Linux alternative: the plain binary in the foreground.
- No configuration. Flow: run the command, open the setup link from the log, enroll a Machine from the empty state.
- The user picks the Machine. It only has to reach the server. Two documented ways, both with the Outpost dialing `localhost`: the host itself (enrolled the normal way, service installed), or a VM that holds the server container and the Outpost both.
- Documented as one Machine. All features work; the clipboard works because localhost is a secure context.
- Thrown away at the end. No convert command, no export. The docs end with a fixed "Remove it" section: the Outpost `uninstall` command plus removal of the container, volume and image.
- It is the README's first command ("Try it").

## 8. Machines and the Outpost

### 8.1 Enrollment

- The enroll dialog shows a one-time `curl | sh`. `customcode enroll-command` prints the same command from the server's own shell (same path, same token).
- While the URL is localhost, the dialog shows the command with a note that it works on this machine only, linking to the three ways. Not blocked.

### 8.2 Service

- Supported: a systemd user unit with lingering (Linux) and a LaunchAgent (macOS).
- A Machine with neither is still enrolled. No service is started and the install prints the one foreground command to put under the user's own supervisor. Documented as working but unsupported.
- The Outpost runs with user privileges only.

### 8.3 Harness discovery

- The Outpost resolves `PATH` once from `$SHELL -l`, the shell a Terminal gets. "Found" then equals "runs in a Terminal" (nvm, mise, Nix included). No fixed directory list.
- Login hints for Codex and Antigravity are conditional ("if this Machine has no browser, ...").

### 8.4 Removal

- The Outpost has an `uninstall` command. It removes the service, the binary, the applied Config Dirs and Antigravity's `~/.gemini/config` link, and puts back a directory that was renamed aside.
- Keys merged into Antigravity's settings file stay and are named in the output: they cannot be told apart from the user's later edits. A settings file that holds nothing but those keys, with the values customcode merged, is removed together with the directories it leaves empty.
- Harness logins and Projects are never touched.
- **Removing a Machine in the UI** (decided for this spec): for a connected Machine the remove dialog has a checkbox "Also uninstall the Outpost on this Machine", on by default. For a disconnected Machine the row is removed and the dialog shows the uninstall command to run there later. An enabled Editor Tunnel is torn down on removal as today.

### 8.5 OS updates

- No permanent row. A Machine shows a warning, worded as a tip, only when updates are pending or a reboot is needed. apt only. Nothing on a Machine without apt, nothing when all is fine.
- Gone: the automatic-updates check and its `sudo` fix command. customcode holds no opinion on how a Machine is updated.

## 9. Features

One binary, one feature set. Nothing is a build-time or install-time option. "Optional" means off until enabled, which today is the Editor Tunnel only.

| Feature | First public version |
| --- | --- |
| Rucksack (Config Dir per Harness, skill import, env variables per Project) | As today. Core. |
| Terminals that survive closed tabs and server restarts | As today. Core. |
| Drop (file drop onto a Terminal) | As today. Highlighted. |
| Presence | As today, and it carries the rolled-up Agent State (9.1). |
| Agent State | New (9.1). |
| Parcel | As today, without the PDF render: a Markdown Parcel downloads as its `.md` source (9.2). |
| Notebook | Project and global. Item types **todo** and **prompt**. The **note** type is cut, with no replacement and no conversion. |
| Telemetry | Claude Code and Antigravity. Reporter moves into the Outpost binary (9.3). Claude Code's model-scoped weekly limit stays on. |
| Editor Tunnel | Off by default, enabled per Machine. UI and docs state before the download that enabling fetches Microsoft's `code` CLI. |
| Repo status | As today. Only its pull-request part needs `gh`; without it one hint links cli.github.com. No other `gh` warning. |
| OS updates | Reshaped into a Machine warning (8.5). |

### 9.1 Agent State

- **Term:** what the agent in a Terminal reports about itself: working, blocked, idle, or none.
- **Source:** the Harness's own report only, through the Program Status Protocol (OSC 7501), read by the Outpost from the PTY byte stream. No hooks, no screen parsing, no timers. All five Harnesses, Antigravity included.
- **States:** working, blocked, idle. The protocol's `done` and `error` show as idle. `clear` means none. The blocked kind is not shown.
- **None is its own case,** not idle: a plain shell, a Harness below its minimum version, a Harness that has not reported yet. Nothing is shown.
- **Live only,** never stored.
- **Where:** on each Terminal's tab, and rolled up to the Project in the sidebar on its Presence dot. Blocked wins over working, working over idle. The exact look is left to the rebuild.
- **No notifications** (browser, sound, push) and no count in the tab title in the first version.
- **Rules for the Outpost and the parser:**
  - Answer every `OSC 7501 ; ?` query with `ESC ] 7501 ; ? ESC \`, with or without a viewer attached. The browser never answers. Pi asks a second time after its trust prompt.
  - Accept the query and the reports with either terminator (`BEL` or `ESC \`).
  - Accept fields in any order and ignore unknown fields (`id`, `title`).
  - A record with `id=` is a child record. Only the root record carries the Terminal's state.
  - No Harness sends anything on `SIGKILL`, and Antigravity sends no `clear` on a clean exit. The Outpost clears the state itself when the reporting process ends, when the Terminal's shell ends and when the Machine disconnects.
  - Set no environment variable for Pi; the reply is the single path.
- **Minimum versions** (go into the per-Harness table): Claude Code 2.1.295, opencode 2.2.0 (the 1.x line has no reports), Pi 1.1.0 (1.6.1 for the trust prompt). Codex 0.170.0 and Antigravity 1.5.24 are confirmed; their first reporting release is not determined. Codex's source carries the reports from 0.163.0 on, but no release before 0.170.0 was run.
- **Known limits:** Codex's "Task is still running" dialog does not report blocked. Captured on Linux aarch64 only.

### 9.2 Markdown Parcel

- The server-side PDF render is gone.
- A `.md` Parcel downloads as `.md` only, like any other Parcel. customcode renders, previews and prints no Parcel, so Machine-authored content never renders on customcode's origin.
- Decided by the owner during the rebuild: the Markdown print in a sandboxed frame, which this section first proposed with the cut as its fallback, is not built. The fallback holds.

### 9.3 Telemetry reporter

- Both reporters (Claude Code, Antigravity) become one subcommand of the Outpost binary. `statusline.py` leaves the Config Dir in both sections.
- The seeded `statusLine` command and the settings guard name that subcommand.
- Antigravity's reporter serves Telemetry only; its Agent State comes through OSC 7501.

### 9.4 Config Dir contents

- **Deploy-owned set:** the skills `customcode-notebook` and `customcode-parcel` (SHARED), `CUSTOMCODE.md` for Claude Code, opencode and Codex, `APPEND_SYSTEM.md` for Pi, `rules/customcode.md` for Antigravity. Their texts are updated: the "GitHub through `gh` only" rule goes, the Notebook skill loses notes, nothing names `statusline.py`.
- **Seeded settings keep a key only if a named customcode feature breaks without it.** Stay: the reporter command (Claude Code, Antigravity), opencode's `instructions` pointer, Claude Code's main-screen renderer pin. Go: opencode's `autoupdate: false` and `share: "disabled"`.
- There is no deploy step any more, so the deploy-owned files ship inside the server binary and reach the store without one.

### 9.5 Per-Harness feature table

- Columns: Config Dir, skills, instructions file, Telemetry, Agent State, minimum version.
- Support is a Harness fact in code. The table in `docs/harnesses.md` (shown in the README and on the promo site) is generated from it and a test keeps them equal. No second table inside the product.

## 10. Releases and upgrades

- One SemVer number per release, shared by server and Outpost. Start at `0.1.0`. `1.0.0` comes when the wire and database promises are meant to hold.
- Stable releases only. A pre-release tag (`-rc.1`) is allowed; the install script never picks it unless pinned.
- **No update check.** The server never calls out. The UI shows the running version with a link to the releases page.
- **Server upgrade:** re-run the install command (verifies, replaces the binary, restarts, keeps data and settings), or replace the binary, or pull the image. No self-update. A server restart kills no shell.
- **Outpost upgrade:**
  - Automatic when the Machine has no running Terminal. Otherwise the Machine row shows "outdated" and an Upgrade button whose confirmation names how many Terminals will die. When the last Terminal on that Machine closes, the Outpost upgrades by itself.
  - The server sends the SHA-256 over the authenticated WebSocket. The Outpost downloads from its server, compares the hash, runs the new binary's self-test, then swaps. It keeps the previous binary and falls back to it when the new one cannot connect.
  - The Inspector shows the hash for comparison with the public checksums.
  - Outposts never move down by themselves.
- **Compatibility:**
  - "Outdated" means the Outpost's version differs from the server's.
  - Within one major version, Terminals always work against a newer server (attach, I/O, resize, kill, new Terminals). That part of the wire only grows.
  - Everything else may be withheld until the Outpost is upgraded; the Machine row says so.
  - During `0.x` the same is intended; a release may break it and its notes must name that.
  - The upgrade part of the wire is frozen for good: an Outpost of any older version can fetch and install the current one.
- **Rollback:** not a feature, not documented. Fixes come as a new release. Only the latest release is supported; no backports.

## 11. Trust promises

- **Nothing is sent to the project:** no analytics, no crash reports, no update check.
- **Published outbound list.** Every outbound connection of server and Outpost is on it, each tied to a feature the user uses:
  - Skill import: server to GitHub, on import or update.
  - Model-scoped weekly limit: the Claude Code reporter to Anthropic's usage endpoint, with the Machine-local login.
  - Editor Tunnel: Machine to Microsoft, only when enabled.
  - Install and upgrade: download from GitHub releases, started by the user.
  - Outpost to the user's own server.
- **Enforcement:** every outbound call of server and Outpost goes through one place with a fixed host list. A test fails when that list and the docs page differ. A new connection in a later release is added to the list and named in the changelog.
- **The browser makes no third-party request:** every asset comes from the user's server. A test on the built bundle pins it.
- **Offline core:** Terminals, Rucksack, enrollment and the Outpost upgrade work when the server has no internet. Only skill import, the Editor Tunnel and the weekly limit degrade.
- **Harness logins and credentials never leave the Machine.**
- **Harness CLIs:** one docs paragraph says they are third-party programs with their own connections, telemetry and auto-update, and names what the seeds set.
- **Security:** reports through GitHub private vulnerability reporting only. Best effort, no deadline, published as an advisory with the fixing release.
- **Support:** GitHub issues only, best effort. No chat, no Discussions. Outside PRs may be closed without review; open an issue first.
- **Project status,** stated in the README: one maintainer, built for and used daily by them, no roadmap promise. If maintenance stops, the repository is archived with a notice.

## 12. Repository and documents

### 12.1 Repository

- A fresh repository `sspross/customcode-go`. Today's Python repository `sspross/customcode` keeps its name, stays private and is archived when the rebuild is done. No issue migration. The Go module path is `github.com/sspross/customcode-go`.
- Private from the start of the rebuild, public when it is finished. The rebuild's commits are the public history, unsquashed.
- Treated as public from commit one: no private hostnames and no secrets in commits, messages, issues or pull-request text.
- Author: "Silvan Spross" with the GitHub noreply address. `user.email` is set on every Machine that commits; GitHub's push block for exposed emails is on.
- Rebuild tickets live in the new repository's issues. This spec is copied into it as a file.
- Hosts in docs, examples and tests use `customcode.example.com` and `*.example`. Fixture Machines are `server`, `laptop`, `vm`. A CI test fails on `tail[0-9a-f]+\.ts\.net` and `\.orb\.local` anywhere in the repository.
- **Before the flip:** a secret scanner over the full history, plus a search for the owner's email, the tailnet hostname and the OrbStack hostname in commits, messages, issues and pull requests. On a finding: push the cleaned history to another fresh repository.

### 12.2 Not carried over

- `web.sh`, `deploy/customcode.service`, `scripts/deploy.sh`, `make deploy`, `docs/deploying.md`. The owner's server is deployed like a stranger's.
- Any mention of OrbStack. `.template.json`. Everything Python.
- `docs/how-it-works.md`, `docs/research/`, the design prototype, the 84 screenshots, the tracked `node_modules/.vite` result file.

### 12.3 Root files

- `README.md`, about 120 lines: name, tagline and one GIF (the Rucksack clip); what it is in three sentences; quick start ("Try it" first, then server command, Machine command, setup link); features, one line each; how it works (one paragraph, one diagram); Trust (4 to 5 lines linking the three documents below); docs links; status and licence. No comparison section.
- `LICENSE`, `NOTICE`.
- `CHANGELOG.md`: hand-written, Keep a Changelog format, upgrade notes first in each section. The release job copies the section into the GitHub release text.
- `SECURITY.md`: supported version, reporting, a five-line threat model, how to verify a release.
- `CONTRIBUTING.md`: issues welcome; outside PRs not a priority; no CLA; how to build and test; the dependency licence rule. No Code of Conduct at launch.
- `GLOSSARY.md`: rewritten for the first version (notes cut, Agent State and setup link added, Presence loses the "dead end" sentence, Version and Outpost updated).
- `AGENTS.md` with `CLAUDE.md` as a one-line import, and `docs/agents/`, written fresh for the Go code.
- `.github/ISSUE_TEMPLATE/`: a bug form (version, install form, OS, Harness and its version), a feature form, a link sending security reports to private reporting.

### 12.4 Pages under `docs/`

Plain Markdown read on GitHub, English only, no docs site, no screenshots.

| Page | Covers |
| --- | --- |
| `install.md` | Script, binary, container; checksum check; setup link; the try-out with "Remove it"; uninstall. |
| `network.md` | The three ways, the URL setting, certificate files. |
| `machines.md` | Enrolling, what the Outpost does and with which privileges, the service cases, removing. |
| `upgrading.md` | Server and Outpost upgrades, backup before migration, no rollback. |
| `harnesses.md` | The per-Harness table and minimum versions. Generated. |
| `what-leaves-your-machines.md` | The outbound list, what a Machine sends to the user's own server, the Harness CLI paragraph. List generated. |
| `configuration.md` | Every setting and CLI command. Generated from the binary. |
| `releasing.md` | Maintainer operations: cutting a release, attestation, the pre-publication scan. |
| `architecture/` | Written fresh, one file per area, reasons only. Holds `outpost-protocol.md`, stated as internal with no stability promise. A name in backticks must exist in the repository. |
| `adr/` | 0001 (Go rewrite, carried over), plus one each for the network model, the licence, the fresh repository and Agent State through OSC 7501. |
| `design/` | `design-notes.md` and `design-system.md` only. |

CI fails when a generated page differs from the code.

### 12.5 Inputs for the promo site

The site is not part of the rebuild. The rebuild delivers what it needs:

- Six clips recorded by Playwright scripts against fixture data, one fixed viewport, dark theme, 5 to 15 seconds each: Rucksack (edit, save, two Machines show the new state), Outposts (paste one command, the Machine appears), surviving Terminals (close the tab, reopen, the agent still runs; the sidebar shows Agent State), file drop, Parcel (an agent mails a file, the browser downloads it), Editor Tunnel.
- Three stills: Telemetry, Notebook, repo status.
- The README GIF is the Rucksack clip.

## 13. Order of the rebuild

Each stage ends in a working state. From stage 4 on, each new stage reaches the owner's own server through the product's own upgrade.

| # | Stage | Working state at the end |
| --- | --- | --- |
| 1 | **Repository and release pipeline.** Create the fresh private repository, noreply identity, `LICENSE` and `NOTICE`. Both binaries build for four targets. CI: tests, lint, dependency licence check, the hostname pattern test, the outbound host list with its test. Release job: checksums, attestation, SBOM, notices, container image, reproducible build recipe. | An `-rc` release exists whose binaries print their version and rebuild bit for bit. |
| 2 | **Server core.** Data directory, SQLite with embedded migrations and the backup rule, loopback bind, URL setting and Origin check, setup link, login, `setup-link`, `reset-password`, the SPA served from the binary with its empty states. | Start the binary, open the setup link, log in to an empty workspace. |
| 3 | **Outposts and Terminals.** Enroll dialog and `enroll-command`, the server hands out the Outpost binary, service install (systemd user unit, LaunchAgent, foreground), dial-home, PTYs, the Machine to Project to Session to Terminal spine, surviving Terminals, Harness discovery through the login shell, plain shell without a Harness. | One command on a Machine, then a Terminal in the browser that survives a closed tab and a server restart. |
| 4 | **Install, network and upgrade.** The install script with host enrollment and the Tailscale offer, the container image's first run, certificate files with reload, the plain-http notice, the endpoint list sent on connect, version reporting, the Outpost upgrade (automatic or by button, hash, self-test, fallback), the frozen upgrade wire, the Outpost `uninstall` and the remove dialog. | The first run of section 7 works end to end on a fresh box and as a try-out, and a second `-rc` upgrades the first in place. |
| 5 | **Rucksack.** Config Dir store with sections, payload, hash and reconcile per Harness, the apply for all five Harnesses (Antigravity's link and settings merge included), deploy-owned files from the binary, seeds, the settings guard, skill import, env variables per Project. | Edit a file in the Rucksack and two Machines show the new state. The owner's server can move to the rebuild here. |
| 6 | **Files both ways.** Drop, Parcel. The Markdown print is cut (9.2). | A file goes from the browser to a remote Terminal and from an agent back to the browser. |
| 7 | **Agent State.** The OSC 7501 parser and reply in the Outpost, clearing on process exit, the tab and sidebar display. One check of Pi's full turn and interrupt against a working key. | Five Harnesses show working, blocked and idle; a killed Harness shows nothing. |
| 8 | **Supporting features.** Telemetry with the reporter subcommand, Notebook (todos, prompts) with its skill, repo status with the `gh` hint, the OS-updates warning, the Editor Tunnel. | Feature-complete against section 9. |
| 9 | **Documents.** README, the seven user pages, the three generated pages with their CI checks, `SECURITY.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, the glossary, the ADRs, `architecture/`, the issue templates, the bundle test for third-party requests. | A stranger can install, connect, upgrade and remove from the docs alone. |
| 10 | **Publication.** Record the clips and the README GIF, run the pre-publication scan, turn the repository public, release `0.1.0`, archive the old repository. | Public. |

## 14. Left to the rebuild

Not decided on purpose; each is an implementation choice inside a decided frame.

- Go libraries (HTTP, WebSocket, PTY, SQLite driver) and how the typed API client of the SPA is generated.
- The names of the settings and of the Tailscale command.
- How the Outpost notices that a reporting Harness has exited.
- The exact look of Agent State on a tab and on the Presence dot.
- Whether the Markdown print is good enough or is cut (9.2). Decided: it is cut.
- An Agent State capture on macOS.

## 15. Contradictions resolved

| Point | Earlier reading | Holds |
| --- | --- | --- |
| Antigravity's Agent State source | Its status line reporter | OSC 7501, like the other four. The reporter is for Telemetry only, and the table states no Antigravity gap. |
| Reply to the OSC 7501 query | Answer the query | Answer every query; Pi asks twice. |
| Form of the laptop try-out | The plain binary | One `docker run`; the binary is the Linux alternative. |
| URL after an install | "Unset" | Unset means `http://localhost:<port>`. |
| Supporting features | "May be cut or made optional" | All stay; only the Notebook's note type and the server-side PDF render are cut. |
| Agent state on the promo site | "If it ships" | It ships, shown inside the surviving-Terminals clip. |
| Seeded opencode keys | `autoupdate: false`, `share: "disabled"` seeded | Only the `instructions` pointer is seeded. |
| `releasing.md` mentions "signing" | A signing step | No key exists; the step is checksums and build attestation. |
| OS updates | A reading with an `ok`/`warning`/`unknown` verdict and a fix command | A warning only when updates are pending or a reboot is needed. |
| Removing a Machine | Open | A checkbox in the remove dialog, on by default (8.4). |

## 16. Sources

- [Positioning: what customcode is and how it compares](https://github.com/sspross/customcode/issues/362)
- [Distribution and language: repackage, rewrite, or rewrite the Outpost only](https://github.com/sspross/customcode/issues/363), with [ADR 0001](https://github.com/sspross/customcode/blob/main/docs/adr/0001-go-rewrite-for-public-distribution.md)
- [Network model: how a stranger reaches the server privately](https://github.com/sspross/customcode/issues/364)
- [Feature set of the first public version](https://github.com/sspross/customcode/issues/365)
- [First run: from the install command to the first Terminal](https://github.com/sspross/customcode/issues/366)
- [Licence](https://github.com/sspross/customcode/issues/367)
- [Git history at publication](https://github.com/sspross/customcode/issues/368)
- [Releases and upgrades: how a server and its Outposts move to a new version](https://github.com/sspross/customcode/issues/370)
- [Promo site content: which features get a demo clip](https://github.com/sspross/customcode/issues/376)
- [Agent state in the first public version](https://github.com/sspross/customcode/issues/377)
- [Project-trust promises: what customcode states about data, releases and support](https://github.com/sspross/customcode/issues/378)
- [Capture what each Harness reports about its state in an Outpost PTY](https://github.com/sspross/customcode/issues/379)
- [Documentation for strangers: which documents exist and what each covers](https://github.com/sspross/customcode/issues/380)
- [Laptop try-out: what it runs, what it leaves out, how it ends](https://github.com/sspross/customcode/issues/381)
- [Owner-specific assumptions: what the rebuild must not carry over](https://github.com/sspross/customcode/issues/382)
- [Check the repository for private values before publication](https://github.com/sspross/customcode/issues/361)
- Research: [comparable tools](https://github.com/sspross/customcode/issues/356), [one-command install of the current Django app](https://github.com/sspross/customcode/issues/357), [what a Go or Rust rewrite buys and costs](https://github.com/sspross/customcode/issues/358), [reaching the server on a private network without Tailscale](https://github.com/sspross/customcode/issues/359), [licence options and removing personal data from history](https://github.com/sspross/customcode/issues/360), [how comparable tools detect agent state](https://github.com/sspross/customcode/issues/375)

