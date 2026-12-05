# Machines

A Machine is a computer your Terminals run on. Each Machine runs an Outpost: a small
program that dials your server over one outbound WebSocket and owns that Machine's
shells. The server never opens a connection to a Machine. There is no ssh, no key to
hand out and no port to open on the Machine.

Outposts run on Linux and macOS, on x86_64 and arm64. WSL counts as Linux. There is no
native Windows build.

## Enrolling a Machine

A Machine is enrolled from the Machine itself, with one command:

1. In the UI choose "Enroll a Machine" and give it a name, for example `laptop`.
2. The dialog shows a one-time command. Run it in a shell on that Machine, as the user
   whose shells you want:

```
sh -c 'script=$(curl -fsS "$1/outpost/install.sh") && sh -c "$script" install.sh --token "$2" --url "$1"' enroll <url> <token>
```

The command downloads the install script from your server first and runs it only when
the whole script arrived: a failed download is a failed command, and nothing runs.

`<url>` is your server's URL and `<token>` a one-time token; the dialog fills in both.
The token works once and expires after 15 minutes.

The same command comes from the server's own shell. `enroll-command` prints it for a
new Machine of that name, or for one that exists already:

```
sudo -u customcode /usr/local/bin/customcode enroll-command --data-dir /var/lib/customcode --name laptop
```

That is the form under the install script; [install.md](install.md) has the forms for
the plain binary and the container. Without `--name` the Machine is named after the
host the command runs on.

What the command does on the Machine:

1. It downloads the Outpost for the Machine's system from your server into
   `~/.customcode/outpost/outpost`. Nothing is downloaded from anywhere else. The
   Machine needs `curl`.
2. The Outpost exchanges the token for the Machine's credential and writes it to
   `~/.customcode/outpost/config.json`, readable by your user alone.
3. It installs the Outpost as a service of your user and starts it: see
   [The service](#the-service).

The Machine must reach the server's URL. While the URL is `http://localhost:<port>`,
the dialog notes that the command works on the server's own host only;
[network.md](network.md) has the three ways to go further.

Running the command again on an enrolled Machine re-enrolls it: use the "Re-enroll"
button of the Machine, or `enroll-command` with its name. The Machine keeps its row and
its Projects and gets a new credential. The service is installed again, which ends the
Terminals that still run there.

With no Harness CLI on the Machine, a Terminal opens as a plain shell and the Machine
row says "no Harness found". customcode never installs a Harness CLI:
[harnesses.md](harnesses.md).

## What the Outpost does

The Outpost runs as your user, with your user's privileges and nothing more. It never
asks for `sudo`, and the server stays an unprivileged process that runs no shell.

- **Terminals.** It starts your login shell (`$SHELL -l`) for each Terminal and keeps
  it running while browsers come and go, and while the server restarts.
- **Harness discovery.** It reads the `PATH` of your login shell once per start and
  looks up the Harness CLIs on it. What it finds is what runs in a Terminal, so a CLI
  installed through nvm, mise or Nix is found.
- **Config Dirs.** It applies what the Rucksack carries: one directory per Harness
  under `~/.customcode/`.
- **Files.** It writes files you drop onto a Terminal to a directory on the Machine.
- **Repo status, OS updates, Telemetry, the Editor Tunnel.** It runs your `git` and
  `gh`, a simulated `apt-get` upgrade, and Microsoft's `code` CLI when you enable the
  tunnel.

[what-leaves-your-machines.md](what-leaves-your-machines.md) lists every program the
Outpost starts, every connection it opens and what it sends to your server.

## The service

The enroll command installs the Outpost under the supervisor it finds.

| Machine | Service | Notes |
| --- | --- | --- |
| Linux with a systemd user session | the user unit `customcode-outpost.service` in `~/.config/systemd/user/` | Lingering is turned on for your user, so the Outpost starts at boot and survives a logout. |
| macOS | the LaunchAgent `com.customcode.outpost` in `~/Library/LaunchAgents/` | Its log is `~/.customcode/outpost/outpost.log`. |
| Neither | none | The Machine is still enrolled. Working, but unsupported. |

- **Linux.** If lingering cannot be turned on, the install warns and prints the command
  that does it: `sudo loginctl enable-linger <user>`. Without lingering the Outpost
  stops when you log out and does not start at boot. The log is read with
  `journalctl --user -u customcode-outpost.service`.
- **macOS.** On a Mac with no login at the screen the agent is started outside a GUI
  session and the install says so: after a reboot it starts again only once you have
  logged in at the screen. The macOS service has been tested against recorded
  `launchctl` calls, not yet on a real Mac.
- **Neither.** A Linux system without a systemd user session, such as most containers.
  The install enrolls the Machine, starts nothing and prints the one command to run in
  the foreground or to put under your own supervisor:

```
~/.customcode/outpost/outpost run
```

Both services restart the Outpost after a failure, five seconds later. They leave it
down after a clean exit, which is how an uninstall ends.

## What the Outpost writes

All of it belongs to your user.

| Path | What |
| --- | --- |
| `~/.customcode/outpost/` | The Outpost binary, its credential (`config.json`), the previous binary after an upgrade (`outpost.previous`), the log on macOS, a small cache for the model-scoped weekly limit, and the `code` CLI with its data if you enabled the Editor Tunnel. |
| `~/.customcode/claude/`, `pi/`, `opencode/`, `codex/`, `antigravity/` | The applied Config Dir of each Harness: the files of the Rucksack, a `hash` file and `.customcode-manifest.json`, the list of the files customcode wrote there. All five are applied, whether the CLI is installed or not. |
| `~/.gemini/config` | A link to `~/.customcode/antigravity`, because Antigravity reads a fixed directory. A real directory found there is renamed to `~/.gemini/config.pre-customcode`, never deleted, and its Machine-local state is copied into the Config Dir. |
| `~/.gemini/antigravity-cli/settings.json` | Antigravity's settings file. The Outpost merges the top-level keys of the carried `settings.json` into it: carried keys win, every other key stays. A file that does not parse is renamed aside the same way. |
| The service file | One of the two paths in the table above. |
| `/tmp/customcode-drops` | Files dropped onto a Terminal. The server's drop directory setting moves it: [configuration.md](configuration.md). |

A Terminal that customcode starts gets each Harness's Config Dir through that
Harness's own variable, for example `CLAUDE_CONFIG_DIR`. A login you make in such a
Terminal therefore lands inside `~/.customcode/<harness>/`. It stays on the Machine:
the Rucksack never stores it and the Outpost never sends it. A Harness's own default
directory, such as `~/.claude`, is not read and not changed. Antigravity's two paths in
the table are the exception.

## Editor Tunnel

The Editor Tunnel is off until you enable it, per Machine. Enabling makes the Outpost
download Microsoft's `code` CLI from Microsoft, unless `code` is already installed on
that Machine, and asks you to log in with GitHub once. The UI says so beside the
enable control, before the download starts. It is the one feature that makes a
Machine download a program from outside your server. Disabling removes the downloaded
CLI, the tunnel's service, its registration and its login.

## Removing a Machine

A Machine that still has Projects cannot be removed. Move or delete its Projects first.

**In the UI.** For a connected Machine the remove dialog has the checkbox "Also
uninstall the Outpost on this Machine", on by default. The dialog then says that the
Outpost answered and is uninstalling itself, or, when it did not answer within a few
seconds, shows the command to run on that Machine. For a Machine that is not
connected the row is removed and the dialog shows that command too. Either way the Machine's credential is gone and its Outpost can never
connect again. An enabled Editor Tunnel is torn down first.

**On the Machine.**

```
~/.customcode/outpost/outpost uninstall
```

This removes the Outpost from the Machine. It does not remove the Machine's row on the
server; do that in the UI.

`uninstall` deletes by list, never by guess. In each Config Dir it deletes exactly the
files named in `.customcode-manifest.json`, then the manifest, the `hash` file and the
directories this leaves empty.

What it removes:

- the service: the systemd user unit or the LaunchAgent, which it then stops;
- `~/.customcode/outpost/` whole: the binary, the credential, the log;
- in each Config Dir, the files customcode wrote;
- the link `~/.gemini/config`, if it still points at customcode's directory. A
  directory that was renamed to `~/.gemini/config.pre-customcode` is put back;
- Antigravity's settings file, only if it holds nothing but the keys customcode merged,
  with the values customcode merged;
- an Editor Tunnel that customcode set up: its service, registration, login and the
  downloaded `code` CLI.

What stays, and is named in the output:

- **Harness logins.** A login made in a customcode Terminal stays where it is, in
  `~/.customcode/<harness>/`, together with everything else in that directory that
  customcode did not write: history, sessions, caches. The output lists those entries.
  Delete the directory yourself when you want them gone.
- **Merged settings keys.** In an Antigravity settings file that holds more than
  customcode's keys, the merged keys stay and are named: they cannot be told apart
  from your own later edits.
- **A Config Dir without a manifest**, or with one that does not parse, is left
  untouched and named.
- **Other directories renamed aside** (`.pre-customcode.2` and later) stay and are
  named. Only the first one is put back.
- **Projects.** Your repositories and working directories are never touched.
- **Lingering** is switched off again when the install switched it on. When it was on
  before, it stays on. The output says which.
- **Dropped files** in the drop directory.

The command exits with a failure and says what is left when something could not be
removed; run it again after fixing the cause. An Outpost started in the foreground is
not stopped by it: stop that process yourself.
