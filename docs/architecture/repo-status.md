# Repo status

- **The server asks, the Outpost reads.** The server sends `repo_status` with the Project's directory
  as stored and no command; the Outpost (`internal/repostatus`) runs fixed `git` and `gh` commands that
  only read. A command string on the wire would be a remote shell.
- **Asked only while someone looks.** The poll of an open Project claims a reading when one is due
  (`ClaimDue`); nothing is collected for a Project no browser shows. The refresh button claims one at
  once (`ClaimRefresh`).
- **A result is matched by its request id and taken only from the Machine that was asked.** Each
  request is answered from its own goroutine on the Machine, so results arrive out of order.
- **Reading must not write.** Every `git` call disables the automatic index refresh; a status poll
  that touches the index would race the agent working in the same repository.
- **`git` and `gh` are found on the login shell's `PATH`**, like the Harness CLIs (`outpost.md`).
- **Only the pull-request part needs `gh`.** Without it there is one hint and the git part still
  shows; a signed-out `gh` shows nothing.
- **An Outpost that never answers is "unsupported" only when it is outdated.** A current one stays
  pending and is asked again, so a slow Machine is not told to upgrade.
- **A disconnect drops the pending requests and keeps the readings**: the last known branch is more
  useful than a blank.
