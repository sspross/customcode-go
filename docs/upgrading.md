# Upgrading

One version number covers the server and the Outpost. The server never checks for
updates and never calls out to look for one: the UI shows the running version with a
link to the releases page, and upgrading is something you start.

Before an upgrade, read the "Upgrade notes" of every release you skip in
[CHANGELOG.md](../CHANGELOG.md). Only the latest release is supported. Fixes come as a
new release; there are no backports.

## Upgrading the server

You upgrade the server. The Outposts then follow by themselves:
[Outpost upgrades](#outpost-upgrades).

A server restart ends no shell. The Outposts own the shells and reconnect on their own.
What a Terminal printed while the server was away is replayed, up to about 1 MB per
Terminal. The scrollback a Terminal showed before the restart is gone.

### Install script

Run the install command again:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh
```

It checks the download against `SHA256SUMS`, replaces the binary, rewrites the unit file
and restarts the server. It keeps the data directory, the settings in a systemd drop-in
and the URL. On a host that is installed already it asks nothing: no network offer and
no enrollment question. It prints a setup link only while no account exists.

A pre-release is installed only when pinned, with the script of that release:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/download/v<version>/install.sh | sh -s -- --version <version>
```

### Plain binary

Stop the server, download the new binary and check it as in
[install.md](install.md#run-the-plain-binary), then start it with the same
`--data-dir`.

### Container

Pull the image, remove the container and run the `docker run` line of
[install.md](install.md#try-it-in-a-container) again. The data is in the volume
`customcode-data` and stays.

```
docker pull ghcr.io/sspross/customcode-go:latest
docker rm --force customcode
```

## The database

- Migrations are part of the server and run when it starts. Any older version upgrades
  directly to any newer one; no release has to be installed in between.
- **Backup.** Before a migration actually runs, the server copies the database into
  `backups/` inside the data directory: `/var/lib/customcode/backups/` under the install
  script, the same path inside the volume for the container. The file is named
  `customcode-<UTC time>-<version>.db`, where the version is the one that last wrote
  the database. A start with nothing to migrate makes no backup. The newest three
  backups are kept; older ones are deleted.
- A migration that fails changes nothing: the database stays as it was, the backup made
  for it is removed, and the server stops with the error.
- A server that finds a database newer than itself refuses to start. An older binary
  therefore never runs on data a newer one has migrated.

The backups cover the database only. They are no replacement for your own backup of
the data directory.

## No rollback

Going back to an earlier release is not a feature. Once a newer server has migrated the
database, the older binary refuses to start on it, and no command migrates backwards.
A backup in `backups/` is the database as the named version left it, without anything
you did afterwards. When a release breaks something, the fix is a new release.

## Outpost upgrades

A Machine's Outpost is "outdated" when its version differs from the server's. The
Machine row says so.

**When it happens.**

- A Machine with no running Terminal is upgraded by the server on its own: when its
  Outpost connects, and when the last Terminal on it closes.
- A Machine with running Terminals is left alone. Its row shows "outdated" and an
  Upgrade button. The confirmation names how many Terminals will end, because the
  upgrade replaces the process that owns them.
- A Machine that is not connected is upgraded when it connects again.
- An Outpost never moves down by itself. One that is newer than the server reads
  "outdated" and stays as it is, unless you press Upgrade.

**How it is checked.**

1. The server sends the path of the build for that Machine's system, its SHA-256 and
   the version over the WebSocket the Outpost authenticated on.
2. The Outpost downloads the build from your server, not from GitHub, and compares
   the SHA-256. On a mismatch it stops.
3. It runs the new build's self-test: the build must start and open a shell on this
   Machine. If it fails, nothing is swapped.
4. It keeps the running build as `~/.customcode/outpost/outpost.previous`, puts the new
   one in its place and replaces itself with it.

**Fallback.** The new build has two minutes to connect to the server. If it does not,
it puts the previous build back and starts that one. The Machine then stays "outdated".
The server does not offer a build that failed this way a second time by itself, and
the Outpost does not try it again; the next release is tried as usual. A failed
download or a checksum mismatch is not remembered, so the Upgrade button tries again.
The reason of a failed upgrade is in the Outpost's log. On Linux it is read with
`journalctl --user -u customcode-outpost.service`; on macOS it is the file
`~/.customcode/outpost/outpost.log`.

**Comparing with the release.** The Inspector shows, per Machine, the system, the
SHA-256 of the Outpost that runs there and the SHA-256 of the build the server hands
out for it. Both are comparable with the `outpost-<os>-<arch>` lines of the release's
`SHA256SUMS`.

**While an Outpost is outdated.** Terminals keep working against a newer server:
opening, attaching, typing, resizing and closing. Other features may be withheld until
the upgrade, and the row says so: changes of the Rucksack are not applied to that
Machine, and repo status may stay empty. Within one major version this holds by
promise. During `0.x` it is the intent; a release may break it, and its upgrade notes
then say so. The upgrade itself is the one part that never changes: an Outpost of any
earlier release can fetch and install the current one.

The upgrade was rehearsed on Linux with a systemd user service, on one processor
architecture. macOS and the other architecture run the same code; it has not been
tried there on real hardware yet.
