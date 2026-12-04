---
status: accepted
---

# The Outpost service restarts only after a failure

The Outpost runs under a systemd user unit or a LaunchAgent, or under neither. The supervisor's restart rule decides what an exit means, and three commands end the process on purpose: a stop by the user, `uninstall`, and an upgrade. We decided that a clean exit means "stay down": the unit carries `Restart=on-failure` and the LaunchAgent carries `KeepAlive` with `SuccessfulExit` false. The Outpost exits with code 0 only when it is meant to stay down, and with another code for everything it wants to be restarted from. An upgrade does not exit at all: the running Outpost replaces itself with the new binary in place, keeping its process id, so no supervisor is involved.

## Considered Options

- **Restart after every exit** (`Restart=always`, `KeepAlive` true), with the upgrade done as "swap the file, then exit 0". Rejected: an Outpost without a supervisor would not come back after an upgrade, and an `uninstall` that ends the process would be answered with a restart.
- **No restart at all.** Rejected: a crash would leave a Machine disconnected until someone logs in to it.

## Consequences

- A Machine without a supervisor upgrades the same way as one with a service.
- A start that fails (no config, an unreadable config) exits with a code other than 0 and is retried. The unit waits 5 seconds between starts and sets `StartLimitIntervalSec=0`, so systemd never gives up; launchd throttles by itself.
- `outpost run` must keep returning 0 on `SIGTERM` and `SIGINT`, and must never return 0 for a failure.
- The fallback to the previous binary after a failed upgrade is also a replace in place, never an exit that counts on the supervisor.
