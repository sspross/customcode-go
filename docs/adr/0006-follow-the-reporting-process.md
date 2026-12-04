---
status: accepted
---

# Clear Agent State when the process that reported it ends

No Harness sends anything on `SIGKILL`, and Antigravity sends no `clear` on a clean exit (ADR 0005). The Outpost is the parent of the shell, not of the Harness, so it gets no signal when a Harness ends. We decided that on every root report the Outpost asks the PTY for its foreground process group (`TIOCGPGRP` on the master), takes the leader of that group as the reporter and holds a handle on that process: a pidfd on Linux, a kqueue `EVFILT_PROC` with `NOTE_EXIT` on macOS. When the handle says the process ended, the Terminal's state becomes none. Neither path needs cgo.

## Considered Options

- **Polling the foreground process group.** Rejected: it is a timer, and a Harness suspended with Ctrl-Z would read as ended because the shell is in front.
- **OSC 133 prompt markers.** Rejected: they exist only when the user's shell emits them.
- **Storing the process id and probing it.** Rejected: a number can be reused by another process; a handle taken while the process lives cannot.

## Consequences

- A report written by the shell itself (the foreground group is the shell's) is followed by nothing: it ends with the shell, which the PTY exit already covers.
- Each report replaces the handle, so a second Harness in the same shell is followed as its own process, and a late exit of the first one clears nothing.
- A Harness started through a wrapper that leads the group (`npx`, `sh -c`) is followed through the wrapper, which lives as long as the Harness.
- A suspended Harness keeps its state: it has not ended.
- A process that is already gone when the Outpost asks counts as ended. A process that cannot be watched for another reason (Linux older than 5.3 has no pidfd) keeps its state until the next report or the end of the shell, and the Outpost logs a warning.
- Known limits: the reporter is whoever is in front when the Outpost reads the report, not provably who wrote it. A process that reports and then hands the foreground to another process group before the Outpost reads is followed through that other group; a process that reports and ends before the Outpost reads leaves its last state until the shell ends. On macOS each followed process holds one thread in `kevent`.
