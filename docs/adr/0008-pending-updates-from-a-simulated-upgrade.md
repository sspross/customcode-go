---
status: accepted
---

# Pending updates are counted from a simulated upgrade

A Machine shows a tip when updates are pending or a reboot is needed (spec 8.5). The Outpost runs as an ordinary user, so the source must work without root. We decided that the Outpost runs `apt-get -s -o Debug::NoLocking=true upgrade` in the C locale and counts the lines that start with `Inst `: the packages that upgrade would install or upgrade. A reboot is needed when `/var/run/reboot-required` exists; `/var/run/reboot-required.pkgs` names the packages that asked for it. The Outpost probes once after each connect and then every 300 seconds, and sends `os_updates` only when the report changed. A Machine without `apt-get` on the Outpost's `PATH` sends nothing.

The simulation was run as a user without root in the `debian:12.0` and `ubuntu:24.04` images. Both exit with 0 and print one `Inst ` line per package.

## Considered Options

- **`apt list --upgradable`.** Rejected: `apt` states that its command-line output is not a stable interface. `apt-get -s` is the form meant for scripts.
- **`/var/lib/update-notifier/updates-available` or `/usr/lib/update-notifier/apt-check`.** Rejected: both exist only on Ubuntu with `update-notifier-common` installed, so Debian would need a second way.
- **Refreshing the package lists first (`apt-get update`).** Rejected: it needs root, and it would make customcode a party in how a Machine is updated.

## Consequences

- The count is only as fresh as the Machine's last `apt update`. customcode never refreshes the package lists; a Machine whose lists are never refreshed shows no pending updates. The tip says where the count comes from.
- `upgrade` leaves out a package it would keep back, so a kept-back package is not counted.
- `Debug::NoLocking=true` lets the simulation run while another apt process holds the lock and without write access to the lock file.
- A simulation that fails counts as nothing pending. The reboot check still reports.
- The program and the marker file sit behind one seam (`osupdates.Machine`): tests hand in a recorded simulation and a temporary file, and never start `apt-get`.
- The server keeps the last report against the live connection, never in the database. The status poll carries an entry for a Machine only while its report says updates are pending or a reboot is needed; a disconnect removes it.
