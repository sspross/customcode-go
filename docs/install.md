# Install

customcode is two programs. The server (`customcode`) holds the web app and the
database. An Outpost runs on each Machine, dials the server and owns that Machine's
shells. This page installs the server and creates your account. Enrolling a Machine is
one command the server hands you; [machines.md](machines.md) covers it.

| Form | For |
| --- | --- |
| [Install script](#install-on-an-always-on-linux-box) | A Linux box with systemd that stays on. |
| [Plain binary](#run-the-plain-binary) | A manual install on Linux, or a first look without `sudo`. |

## What customcode is not for

- **One developer.** One account. No teams, no second user, no permissions.
- **Private network only.** Exposing the server to the public internet is not supported
  and not designed for. There are no passkeys, no second factor and no rate limits.
- **No hosted service.** You run the server yourself.
- **Server on Linux.** There is no server for macOS and no container image. Outposts run
  on Linux and macOS, on x86_64 and arm64. There is no native Windows build; WSL counts
  as Linux.

## Install on an always-on Linux box

For a Linux host with systemd, on x86_64 or arm64. It needs `curl`, `sha256sum` or
`shasum`, and `sudo` (or run it as root).

```
curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh
```

This installs the newest stable release. A pre-release is installed only when pinned.
To pin a version, take the script of that release and name the version:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/download/v<version>/install.sh | sh -s -- --version <version>
```

What the script does, in this order:

1. It downloads the server binary and the `SHA256SUMS` file of the release from GitHub
   and compares the checksum. On a mismatch it stops before it changes anything.
2. It names the three things it needs `sudo` for, then does them:
   - the binary `/usr/local/bin/customcode`;
   - the system user `customcode` with its data directory `/var/lib/customcode`;
   - the systemd unit `/etc/systemd/system/customcode.service`, enabled and started.
3. It waits until the server answers on `127.0.0.1:8000`. The server listens on this
   host only. The script never opens it to a network without being asked.
4. If it finds a supported private-network tool on the host, it shows the command that
   would make the server reachable through it and asks before running it. The default
   answer is no. [network.md](network.md) describes that command.
5. It asks "Enroll this host as your first Machine? [Y/n]". On yes, the Outpost is
   installed for the user who runs the script, so your shells run as you and the server
   stays unprivileged. Without a terminal to ask on, or when the script runs as root, it
   asks nothing and prints the command instead.
6. It prints the setup link. While the server is reachable on this host only, it also
   prints an `ssh -L` line that forwards the port to your own computer.

Open the setup link and pick a username and a password: see
[The setup link](#the-setup-link).

Running the script again upgrades the server: see [upgrading.md](upgrading.md). The same
script removes everything again: see [Uninstall](#uninstall).

### Commands on an installed server

The script calls the binary by its full path and passes the data directory. Do the same:

```
sudo -u customcode /usr/local/bin/customcode setup-link --data-dir /var/lib/customcode
sudo -u customcode /usr/local/bin/customcode reset-password --data-dir /var/lib/customcode
sudo -u customcode /usr/local/bin/customcode enroll-command --data-dir /var/lib/customcode --name laptop
```

The server's log:

```
sudo journalctl -u customcode.service -n 50
```

### Settings on an installed server

The script rewrites the unit file on every run, so a setting never goes there. Put it
into a systemd drop-in, which the script leaves alone:

```
sudo systemctl edit customcode.service
```

In the editor, one line per setting. This example moves the server to port 8100:

```
[Service]
Environment=CUSTOMCODE_PORT=8100
```

Then restart the server:

```
sudo systemctl restart customcode.service
```

[configuration.md](configuration.md) lists every setting. A command you run by hand
does not read the service's environment. If the drop-in sets `CUSTOMCODE_PORT` or
`CUSTOMCODE_URL`, pass `--port <port>` or `--url <url>` to `setup-link`,
`reset-password` and `enroll-command` as well.

## Run the plain binary

For a manual install on Linux, and for a first look that needs no `sudo` and no
systemd. Download
the binary for your processor (`customcode-linux-amd64` or `customcode-linux-arm64`) and
the checksums file, check the download, and start the server in the foreground:

```
curl -fsSLO https://github.com/sspross/customcode-go/releases/latest/download/customcode-linux-amd64
curl -fsSLO https://github.com/sspross/customcode-go/releases/latest/download/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
chmod +x customcode-linux-amd64
./customcode-linux-amd64 serve --data-dir ./customcode-data
```

- `--data-dir` is required. The directory is created when it is missing and holds the
  database and every other file the server writes. The server writes nothing to your
  home directory.
- The server listens on `127.0.0.1:8000` and prints the setup link after the
  `listening on` line.
- Ctrl-C stops it. Nothing restarts it; a supervisor for it is yours to set up.

Other commands take the same data directory. Run them in a second terminal while the
server runs:

```
./customcode-linux-amd64 enroll-command --data-dir ./customcode-data --name laptop
```

To remove this form: on each enrolled Machine run the Outpost's `uninstall` command
([machines.md](machines.md#removing-a-machine)), then stop the server and delete the
binary and the data directory.

## Check a download

Every release has a `SHA256SUMS` file over the eight binaries: the server and the
Outpost, each for Linux and macOS on amd64 and arm64. No GPG or cosign key exists.

- **The install script** checks the server binary against `SHA256SUMS` by itself and
  installs nothing on a mismatch. The script is not listed in `SHA256SUMS`. To read it
  before running it, download it without the `| sh` part.
- **A binary you downloaded** is checked with `sha256sum --ignore-missing -c SHA256SUMS`
  (on macOS `shasum -a 256 --ignore-missing -c SHA256SUMS`) in the directory that holds
  both files.
- **The Outpost** comes from your own server, never from GitHub. The Inspector shows,
  per Machine, the SHA-256 of the Outpost that runs there and the one your server hands
  out. Compare them with the `outpost-<os>-<arch>` lines of `SHA256SUMS`.
- **Build attestation.** `gh attestation verify <file> --repo sspross/customcode-go`
  confirms that a release binary was built by this repository's release workflow at
  the tagged commit. GitHub offers attestations for public repositories only. A release
  cut before the repository became public has checksums and no attestation, and the
  command finds nothing for it.

[SECURITY.md](../SECURITY.md) lists the other checks: the SBOM and the rebuild of a
release from its tag.

## The setup link

Login is always required and there is exactly one account: a username and a password.
The account is created through a setup link.

- The link works once and does not expire. Until it is used, nobody can log in.
- The server prints it at start while no account exists: in the output of the install
  script, in the foreground output of the plain binary.
- `setup-link` prints a new link and invalidates the earlier one. It refuses once an
  account exists.
- `reset-password` is for a lost password. It prints a setup link that replaces the
  username and the password when used and ends every open session. Until someone
  opens it, the old login keeps working.

Both commands need access to the data directory, which is what protects them. The
forms of the commands are under
[Commands on an installed server](#commands-on-an-installed-server).

## Uninstall

The install script removes what it made. Run it on the server's host, as the user who
ran the install:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh -s -- --uninstall
```

It lists what it removes, asks once, and then removes:

1. the Outpost of the user who runs it, when this host is enrolled as a Machine: the
   Outpost's own `uninstall` command, which [machines.md](machines.md#removing-a-machine)
   describes. If that fails, the script stops and leaves the server as it is;
2. the systemd unit `/etc/systemd/system/customcode.service` with its drop-ins;
3. the binary `/usr/local/bin/customcode`;
4. the system user `customcode` and the data directory `/var/lib/customcode`. That
   deletes the database with your account, the Rucksack, the Notebook and the backups.

The default answer is no, and a no removes nothing. Without a terminal to ask on the
script removes nothing either, unless `--yes` follows `--uninstall`. Run as root, it
removes the server and no Outpost.

What the script cannot reach:

- **Other Machines.** Remove each one first, while the server still runs: in the UI with
  "Also uninstall the Outpost on this Machine" checked, or with the Outpost's `uninstall`
  command on the Machine.
- **The network.** If you made the server reachable through a private-network tool or a
  certificate, undo that as [network.md](network.md) describes.

For the plain binary, stop the server and delete the binary and the data directory.
