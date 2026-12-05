# customcode

A self-hosted web app for working with terminals, and the coding agents running in them, on your own repos, from any browser on your private network. The browser is only a viewer: the shells run on the Machines where the repos live, never on the customcode server. Machines dial home: each runs an Outpost holding one outbound connection to the server, and terminals, Config Dir sync and Drops all ride that connection. There is no ssh anywhere.

## Language

**Machine**:
A host enrolled with customcode by installing an **Outpost** on it. Enrollment is one command carrying a single-use token that is valid for 15 minutes; after it the Machine needs no inbound reachability, only outbound reach to the server's URL.

Its row shows live facts: connection and round-trip time, the Outpost's state and version, one check per **Harness** CLI (`claude`, `pi`, `opencode`, `codex`, `agy`) reading as the detected version, and one `config dir · <harness>` check per Harness reading as a state (current, failed, pending). A check the Outpost never reported on reads **unknown**, never missing: absence of knowledge is not drift. A missing CLI carries the copyable install command; customcode never installs one. With no Harness CLI at all the row says "no Harness found" and a **Terminal** opens as a plain shell.

A Machine is **fit** when no Harness it reported on has an apply error and none is still waiting for its first apply. An unfit Machine **takes no new Terminals** and refuses them with the Outpost's real error; one that has never applied is *not yet* fit, which the reconcile on connect clears on its own. Fitness is a failed or absent apply, never a missing CLI, and never hash equality with what the server currently holds: a save whose reconcile is in flight and an outdated Outpost that is withheld the payload are both healthy. Terminals already running on a Machine that turns unfit are untouched.

A Machine with pending OS updates or a needed reboot shows a warning worded as a tip, and nothing otherwise. It is read from apt without root and without refreshing the package lists; a Machine without apt never shows it. customcode holds no opinion on how a Machine is updated.

Removing a Machine in the UI can also uninstall its Outpost while it is connected; for a disconnected Machine the dialog shows the command to run there later. A Machine that was offline while the server's URL changed must be enrolled again, and its row says so.
_Avoid_: host, VM, remote, node, ssh destination

**Outpost**:
customcode's program on a **Machine**: one binary, run with user privileges only, that dials home over one WebSocket and owns the Machine's PTYs. Shells therefore survive server restarts and network blips: the Outpost buffers output while disconnected and replays it on reconnect. Bulk payloads (a Config Dir, a Drop, its own upgrade) travel as separate requests the Outpost starts, authenticated with its credential.

It runs under a systemd user unit with lingering (Linux) or a LaunchAgent (macOS). A Machine with neither is still enrolled and gets the one foreground command to put under the user's own supervisor.

The server holds the Outpost builds for every supported platform, so an upgrade needs no internet. An Outpost is **outdated** when its **Version** differs from the server's. An older one is upgraded **automatically when no Terminal runs on the Machine**, on connect and when the last Terminal closes; otherwise the row offers an Upgrade button whose confirmation names how many Terminals will end, because an upgrade restarts the process and every shell on the Machine ends with it. The Outpost downloads the build from its server, compares the SHA-256 the server sent, runs the new build's self-test, keeps the previous build and falls back to it when the new one cannot connect. A build that failed is not offered again until the server holds another; the Upgrade button still retries it, and the failure is shown with the Outpost's error until then. Outposts never move down by themselves.

`outpost uninstall` removes the service, the Outpost's own directory, what customcode wrote into each **Config Dir** and the Editor Tunnel it set up, and its output names what stayed. Harness logins and Projects are never touched.
_Avoid_: agent (taken), daemon, worker, client

**Setup link**:
The one-time link that creates customcode's single account: whoever opens it picks the username and password. It does not expire, and until it is used nobody can log in. The server prints it at every start while no account exists; `customcode setup-link` prints a new one and invalidates the old. A lost password is reset the same way: `customcode reset-password` prints a setup link, and using it replaces the account's credentials and ends every session.
_Avoid_: invite, signup, registration, magic link

**Editor Tunnel**:
An optional VS Code Remote Tunnel a **Machine** offers, so the user's own desktop VS Code opens a **Project**'s working tree directly (⌘O). Off until enabled, per Machine. Enabling downloads Microsoft's `code` CLI to the Machine unless it already has one, which the UI states before anything is fetched, and registers the tunnel as a service there, so it outlives the Outpost and survives reboots. Outbound-only, like everything else a Machine does. The trust root is the user's own GitHub account, joined by a one-time device code the UI relays: customcode never holds the credential, and the tunnel is visible only to that account's VS Code. Disabling removes what enabling created (service, tunnel registration, login), each step best effort; removing a Machine and uninstalling its Outpost attempt the same cleanup. The accepted cost is a GitHub and Microsoft account coupling and Microsoft's relay in the path.
_Avoid_: ssh link, remote editor, code server

**Project**:
A remote codebase registered with customcode: a **Machine** plus a directory on it. Registered manually; nothing is discovered on or run against the server's own filesystem.
_Avoid_: repo, workspace, folder, local project

**Session**:
The group of **Terminals** open on a **Project**, arranged in splits. At most one Session per Project, rooted at the Project's directory.
_Avoid_: workspace, tab group, window

**Terminal**:
One interactive shell on a **Project**'s **Machine**, spawned and owned by that Machine's **Outpost**, displayed as one split pane of a **Session**. Terminals are agent-agnostic: any CLI runs in them. A Terminal whose Machine has no connected Outpost is *unreachable* (the shell may still be alive there), distinct from *exited* (respawnable).
_Avoid_: pane, tab, console, tty

**Agent State**:
What the agent in a **Terminal** reports about itself: **working**, **blocked**, **idle**, or **none**. The only source is the Harness's own report through the Program Status Protocol (OSC 7501), which the **Outpost** reads from the Terminal's byte stream and answers queries for: no hooks, no screen parsing, no timers. All five Harnesses report, each from a minimum version on. The protocol's `done` and `error` show as idle; the kind of a blocked report is not shown.

None is its own case and shows nothing: a plain shell, a Harness below its minimum version, an agent that has not reported yet. No Harness reports when it is killed, so the Outpost returns the state to none itself when the reporting process ends, when the shell ends and when the Machine disconnects. Live only, never stored. It shows on the Terminal's tab and, rolled up per Project, on the **Presence** dot. There are no notifications.
_Avoid_: agent status, lifecycle state, busy flag, activity indicator

**Presence**:
Whether a **Project** has at least one shell running right now: the sidebar's filled (●) versus hollow (○) dot, read from the server's live picture of connected Outposts and their shells. Exited Terminals and the Terminals of an unreachable Machine do not count: Presence answers "is a shell running there", never "could one be". The dot also carries the Project's rolled-up **Agent State**, which replaces the filled circle when any of its Terminals reports one: blocked wins over working, working over idle.
_Avoid_: agent status, online flag

**Telemetry**:
The live usage snapshot a **Terminal**'s agent reports while running, for the two Harnesses that have a reporter: Claude Code and Antigravity. One snapshot per Terminal, latest only: model, effort, context-window use and the plan rate-limit windows (5-hour and weekly). Live state that ends with the server process, never kept as history.

The reporter is a subcommand of the **Outpost** binary that the Harness runs as its status line command. Each of the two CLIs allows exactly one such command and hands the numbers only to it, so the one command both prints the line (model, context use, directory) and reports. The report is posted to the user's own server from a detached process, addressed by the per-Terminal token, and is an allowlist of fields, so nothing else in the Harness's payload leaves the Machine. Both reporters send one snapshot shape; Antigravity's reduces its named quota windows to the tightest 5-hour and the tightest weekly one, so the limit shown is the one hit first. Claude Code runs the command on a timer, Antigravity on events only, so an idle Antigravity snapshot ages. Pi, opencode and Codex have no status line command and report nothing.

Claude Code's reporter adds what its status line input lacks: the **model-scoped weekly limits**. It reads them from Anthropic's usage endpoint with the access token in the Machine-local login file: read, never written, never renewed, sent to that endpoint only, never to the customcode server. It fetches at most once per five minutes per Machine, whatever the number of Terminals, into a cache in the Outpost's own directory, and reports the cached list until it is thirty minutes old. Any failure leaves the list out, and so does a Machine whose login is not in that file (macOS keeps it in the Keychain).
_Avoid_: metrics, stats, analytics, usage history

**Notebook**:
A **Project**'s list of typed items an agent can read and write from its **Terminal**, plus one global Notebook that rides into every Project. An item has a type, a title, an optional Markdown body and a done flag. Two types: **todo**, actionable with a done state, and **prompt**, reusable prompt text the user can insert into a Terminal. Each Notebook keeps its own todo order: new todos enter at the top, and completing one leaves its position unchanged. An agent writes over the terminal token through the deploy-owned `customcode-notebook` skill, so "add this as a todo" lands without leaving the Terminal, and the browser shows the change without a reload.
_Avoid_: action, macro, todo list, snippet, tasks, memo

**Drop**:
A local file landed onto one **Terminal** by drag-and-drop or paste: the server spools it, the Machine's **Outpost** fetches it into a flat scratch directory outside any repo, and customcode types its path into that Terminal (path plus one space, never Enter) so the agent can read it. The filename is generated by the server and inert. Rides the Outpost's connection.
_Avoid_: attachment, upload, share, paste (as a noun)

**Parcel**:
A file an agent mails home from a **Machine**, collected in the browser: the mirror of **Drop**. It does **not** ride the Outpost's connection: the shell posts one multipart request straight at the server, addressed by the per-Terminal token, which resolves to a live Terminal and its Project. The Machine's part ends when the request returns, so a Parcel stays collectable after that Machine goes dark.

Parcels are held in a spool and a ledger that a server restart clears by design. The browser downloads one as an **attachment** under a sanitized inert filename, never inline: customcode renders, previews and prints no Parcel, a Markdown one included, because Machine-authored content rendered on customcode's origin would run with the user's session. Collecting never consumes. A Parcel leaves by exactly three doors: the user dismisses it, it reaches its age limit, or the count limit evicts the oldest.

The agent reaches Parcels through the deploy-owned `customcode-parcel` skill, which does nothing outside a customcode Terminal.
_Avoid_: download (as a noun), export, attachment, upload (as a noun)

**Rucksack**:
The one bag of setup the user carries onto their **Machines**: a single surface beside Projects and Machines, never a list. It holds the **Config Dir**, edited right there, and env variables, as two tabs (`config dir` and `environment`).

The Config Dir tab is an editor over exactly what the store holds. Its navigator has four columns: SHARED, one Harness picked in that column's head, the resolved **result** that Harness receives, and the editor. A file is addressed by path **and** section. A row in a Harness section that shadows a shared path shows as an **override** there, and a result row that came from SHARED offers to override it for that Harness; the offer is absent where an override is refused (see Config Dir). Skills are imported from a GitHub repository by `owner/repo`, then updated or removed as one source. Deploy-owned files and imported skills refuse edit and delete. Every write reconciles every connected Machine on its own; nothing is pressed.

An env variable has a name, a value and a secret flag: names are unique across the Rucksack, a secret is write-only, and the names customcode sets at a spawn are refused. Each variable is ticked into the Projects whose Terminals receive it, defaulting to none. Env variables are the only thing carried per Project: every Project on a Machine gets every Config Dir that is applied there.
_Avoid_: global env, Environment (as a surface of its own), settings store, backpack

**Harness**:
A coding CLI customcode carries a **Config Dir** for and probes for on a **Machine**. A Harness is a fixed set of facts: its binary, the variable a spawn sets to point it at its Config Dir (or the fixed path linked there in its place), where the Config Dir is applied, its instructions and settings files, which paths customcode owns and which are the Machine's own, whether it has a **Telemetry** reporter, and from which version it reports **Agent State**. **The set is code, not data**: a Harness is added by a release, never by a row. The Outpost looks each binary up on the `PATH` of the user's login shell, so "found" equals "runs in a Terminal". `docs/harnesses.md` holds the table generated from the facts.

Five members:

- **Claude Code** (`claude`, `CLAUDE_CONFIG_DIR`): customcode's instructions in `CUSTOMCODE.md`, imported by one `@CUSTOMCODE.md` line in the user's `CLAUDE.md`; settings `settings.json`; Telemetry reporter; Machine-local login `.credentials.json`.
- **Pi** (`pi`, `PI_CODING_AGENT_DIR`): customcode's instructions in `APPEND_SYSTEM.md`, which Pi appends to its system prompt; settings `settings.json`; Machine-local `auth.json`, `trust.json` and `sessions/`.
- **opencode** (`opencode`, `OPENCODE_CONFIG_DIR`): customcode's instructions in `CUSTOMCODE.md`, named by an `instructions` entry in the user's `opencode.json`. Its variable is **additive**: the Machine's own `~/.config/opencode` keeps applying underneath and customcode's files win a collision. It keeps no Machine-local state in the Config Dir.
- **Codex** (`codex`, `CODEX_HOME`): customcode's instructions in `CUSTOMCODE.md`, which one line in the user's `AGENTS.md` asks the agent to read; settings `config.toml`, the one settings file that is TOML. `CODEX_HOME` is Codex's whole home, so its login, sessions, history, logs, caches and SQLite databases sit inside the carried directory and are all Machine-local, the databases by filename suffix because Codex versions their names. It also owns `skills/.system`, where it unpacks its bundled skills.
- **Antigravity** (`agy`, no variable): `agy` reads the fixed `~/.gemini/config`, so the Outpost makes that path a symlink to the Config Dir. customcode's instructions are the always-on rule `rules/customcode.md`; settings `settings.json`, merged into the file `agy` really reads; Telemetry reporter; Machine-local `config.json` and `.migrated` at the root only, plus `projects/`, `plugins/` and `sidecars/`.

Where customcode's instructions arrive through a line or entry in a file the user owns (Claude Code, opencode, Codex), deleting it is the user's off switch, never validated and never restored. Pi and Antigravity load theirs with no such line, so there is no off switch: the accepted cost, stated. Codex's line is an instruction the agent follows, not an import the CLI expands.
_Avoid_: agent, CLI, runtime, tool

**Config Dir**:
The one directory customcode lands on a **Machine** for a **Harness**, at `~/.customcode/<harness>`. A Machine holds one per Harness, each with its own content hash, its own reconcile and its own apply, so a failed apply for one leaves the others intact.

*The store.* The server's database holds one row per file, and a row's path is exactly the applied file's path. Each row sits in a **section**: SHARED, which every Harness receives, or one Harness's own. The section is never part of the path or of the content hash; paths are unique per section, so one path can be a shared file and a Harness's own file at once. A Harness's payload is its own section plus SHARED, and a Machine sees one flat tree per Harness with no sections in it. **The store is the source of truth**: changing the shared setup is an edit and a save in the **Rucksack**.

*Override.* A row in a Harness section wins over a SHARED row of the same path, for that Harness only. For a **skill** the unit is the skill directory, wholesale: a Harness section holding any file under `skills/<name>/` replaces the whole shared skill of that name, so no Harness receives a skill assembled from two sections. Two things can be shadowed by no section, in either direction: a deploy-owned path and an imported skill. An override is one action the store performs whole or refuses whole, naming the cause.

*Deploy-owned.* Seven units **ship with the server** and refuse edit and delete: the skills `customcode-notebook` and `customcode-parcel` in SHARED, `CUSTOMCODE.md` for Claude Code, opencode and Codex, `APPEND_SYSTEM.md` for Pi, and `rules/customcode.md` for Antigravity. They are embedded in the server binary and written into the store at every server start, so a release can correct them. They are customcode's own words to an agent about its features; nothing of the user's is in them.

*Seeds.* Each Harness's own instructions file (`CLAUDE.md` or `AGENTS.md`) and settings file are written once per database and are the user's from then on; a deleted seed does not come back. A seeded settings file holds a key only where a customcode feature breaks without it: the reporter command for Claude Code and Antigravity, the `instructions` entry for opencode, and Claude Code's main-screen renderer.

*Settings guard.* A settings file must parse in its Harness's format on save, as a JSON object or as TOML for Codex. For Claude Code and Antigravity `statusLine.command` must also keep running the Outpost's reporter for that same Harness, the one key **Telemetry** hangs on. No single command runs both reporters, so a `settings.json` holding one belongs in each Harness's own section.

*Machine-local state* can never become a row in any section: every Harness's login, session stores, histories, caches and databases (the Harness entries name them). The names are refused case-insensitively and as any path segment, because a Machine may have a case-insensitive filesystem and a directory named after a login is a login destroyed.

*Skills.* An imported skill lands in SHARED under upstream's own directory name, bytes exactly as published. It belongs to its source (one per repository), is read-only, and goes away with it. A name another source or a hand-written skill holds is refused, and an import is all-or-nothing. A collision with a Claude Code built-in command is deliberately not detected, because a built-in is not a row and a list of them would go stale with every Claude Code release; the accepted consequence is that an imported skill named like a built-in replaces it. A skill directory's name is lowercase letters, digits and hyphens.

*Apply.* Landing a Config Dir is **reconciliation, never an operation**. The Outpost reports one content hash per Harness, each differing hash gets its own payload on connect, and every store write runs the same comparison for every connected Machine. There is no Sync button. The Outpost **overlays** the payload: it deletes none of the directory's own state and never writes or deletes Machine-local state. It writes a **manifest** of the files it wrote; a skill file that is gone from the payload is deleted by that manifest, a file made on the Machine stays, and `outpost uninstall` deletes by the manifest alone, so a directory without one is left untouched. For Antigravity the apply also links `~/.gemini/config` to the Config Dir, renaming a real directory found there aside and never deleting it, and merges the carried settings into `~/.gemini/antigravity-cli/settings.json`: a carried top-level key wins, every other key stays, and a key no longer carried is not removed. The hash is written **last**, so a Machine never attests to content it half holds. A failing apply is retried a bounded number of times, then reported as that Harness's error on the Machine's row.

*Withholding.* The payload is withheld from an **Outpost** whose **Version** differs from the server's. Such a Machine keeps the Config Dirs it already applied and shows the outdated state; upgrading brings it current on every Harness.

*Spawn.* A **Terminal**'s spawn sets each Harness's variable at that Harness's Config Dir where it is applied, plus one terminal token and the server's URL per Terminal. customcode writes only under `~/.customcode/`, never into a repo or a Harness's own home, with Antigravity's link and merged settings file as the two exceptions. A Project's own Harness configuration still applies. Logins are Machine-local: the user logs in once per Machine, and a login never reaches the server. An applied Config Dir is never edited on a Machine; a reconcile overwrites it.
_Avoid_: dotfiles, plugin, profile, agent home

**Version**:
Which customcode is running: one SemVer number per release, shared by the server and the **Outpost**. The browser shows the server's version in one place, `◧ customcode <version>`, linked to the releases page; the server never checks for updates. A Machine's row shows its Outpost's version and, for comparison with the published checksums, the hash of its build. **◧** (U+25E7) is customcode's mark; there is no logo. Loading states render the mark as a spinner: ◧ ◩ ◨ ◪ cycling.
_Avoid_: build number, commit
