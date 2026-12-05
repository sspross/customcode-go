# Enrollment

- **A Machine is enrolled from the Machine**, with one command that carries a one-time token. The
  server never reaches out, so it needs no way in and no ssh.
- **Token and credential are random and stored as hashes** (`CredentialHash`). A copy of the database
  enrolls nothing and connects nothing.
- **A token works once and for a short time** (`EnrollTokenLifetimeSeconds`). It is shown in a dialog
  and pasted into a shell, so it is treated as seen by others.
- **The exchange hands out the credential and the endpoint list** (`EnrollPath`). The Outpost dials
  only those endpoints, and the reporter posts only to them (`telemetry.md`).
- **The command downloads the whole install script before running any of it** (`InstallCommand`). A
  pipe into `sh` exits 0 when the download fails and runs the first half of a script that broke off.
- **The Outpost comes from the user's own server**, not from a release host: the server embeds the
  builds (`builds.md`), so enrolling needs no internet and the build always fits the server.
- **A URL that reaches this host only is marked** (`ReachesThisMachineOnly`). `localhost` is right for
  enrolling the server's own host and wrong for every other Machine, and the command cannot tell.
- **A changed endpoint list is not pushed.** A connected Outpost receives it in `hello_ok`; one that
  can no longer connect is marked "re-enroll" (`EndpointListMark`), because only the Machine can fix
  it.
- **`enroll-command` prints the same command from the server's shell**, for the first Machine and for
  the install script, which runs it as the service user.
