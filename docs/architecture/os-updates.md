# OS updates

- **A warning on the Machine, nothing more.** customcode installs nothing and refreshes no package
  list. It reports what the Machine's own last `apt` update left: how many updates are pending and
  whether a reboot is required.
- **Pending updates are counted from a simulated upgrade** (ADR 0008 in `docs/adr`), which needs no
  root and changes nothing.
- **A Machine without `apt-get` sends nothing**, and the server shows nothing: unknown is not a
  warning.
- **Reported on connect, then on change.** The Outpost probes every few minutes
  (`internal/osupdates`) and sends `os_updates` only when the answer differs from the last one sent.
- **The server keeps the last report against the live connection** (`internal/osupdatewarning`). After
  a disconnect the Machine reads as unknown, never as "up to date".
- **The poll has an entry only when there is something to say** (`os_updates` in `api.StatusOut`): no
  pending update and no reboot is an absent key, so the SPA needs no rule for "nothing".
