---
status: accepted
---

# The install script runs the Tailscale command as root

`customcode tailscale` needs two rights at once: it runs `tailscale serve`, which the Tailscale daemon allows root and its configured operator only, and it writes the URL into the database in the data directory, which under the install script belongs to the `customcode` system user alone. The server install script, which offers the command, has to pick the user. We decided that it runs the command as root: `sudo /usr/local/bin/customcode tailscale --data-dir /var/lib/customcode --port <port> --yes`, shown before the question, followed by a restart of the service so the server reads the new URL.

Root holds both rights without changing anything on the host that outlives the command. The files in the data directory keep their owner: the server is running at that point and has created the database and its journal files, and SQLite gives a journal file it creates as root the owner of the database. The container test of the install script fails when a file in the data directory has another owner after the command.

Every other command that touches the store is run as the service user (`sudo -u customcode /usr/local/bin/customcode <command> --data-dir /var/lib/customcode`). The install script calls the binary by its full path in both forms, because the `secure_path` of `sudo` leaves `/usr/local/bin` out on some distributions.

## Considered Options

- **As the `customcode` user, made the Tailscale operator first** (`tailscale set --operator=customcode`). Rejected: it leaves the server's own user with standing control over the host's Tailscale, and that user is meant to hold no right beyond its data directory.
- **As the invoking user, made the Tailscale operator first.** Rejected: that user cannot write the data directory, and the operator setting would be a second lasting change the user did not ask for.
- **Split in two in the install script**: `sudo tailscale serve` there, then a command that only stores the URL as the service user. Rejected: the spec asks for one customcode command that shows what it runs, and the `tailscale serve` line would exist twice.

## Consequences

- The command must not be run as root before the server has started once: files root creates in an empty data directory would belong to root. The install script runs it only after the server answered.
- A user who runs the command by hand uses the same line the script prints, and restarts the service afterwards.
- The settings the install script must keep across an upgrade are outside the unit file it rewrites: the URL in the database, everything else as `CUSTOMCODE_*` variables in a systemd drop-in (`systemctl edit customcode`). The script reads `CUSTOMCODE_PORT` and `CUSTOMCODE_URL` from the unit's effective environment and passes them to the commands it runs.
