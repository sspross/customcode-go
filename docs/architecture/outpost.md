# Outpost

- **The Outpost links no server code.** It runs on every Machine with the user's rights, so what it can
  do is what its own packages hold. A test lists the packages the Outpost binary may link
  (`outpostPackages`) and fails a build that links another one. The list names what is allowed, not
  what is forbidden: a list of server packages went stale without a failure whenever a server package
  was added and not listed. The packages both binaries share (`packagesOfBothBinaries`) stay on the
  standard library.
- **A feature registers itself, as on the server** (`RegisterFeature`). The run command built every
  feature by hand and was edited for each one. It now builds only the three whose wiring is real: the
  Terminals and the Config Dir apply, which the `hello` reads, and the tools report, which the apply
  calls after a sync (`tools.Report`) and whose login `PATH` the others share (`outpost.Machine`). What
  must end with the process is a stop hook (`OnStop`), run last-registered first when the run ends.
- **One binary, subcommands.** The service, the install, the uninstall, the self-test and the status
  line reporter are the same file at `outpostpath.BinaryTilde`. An upgrade replaces all of them at once
  and no second file can be out of date.
- **An upgrade replaces the process in place and never exits** (ADR 0007 in `docs/adr`). The supervisor
  restarts the Outpost only after a failure, so a clean exit means "stay down" and an uninstall is not
  undone by a restart. "Swap and exit" would need the opposite policy, and would not work at all on a
  Machine without a supervisor.
- **The new build owns the fallback.** It starts with a pending record beside the binary and puts the
  previous binary back when no `hello_ok` arrives within its window. The window counts from the swap
  time in the record, so a build that crashes and is restarted does not get a fresh one. A build too
  broken to run this logic is what the self-test before the swap is for.
- **A failed target is remembered and not tried again on an offer** until the server offers another
  hash. Without that, a build that fails on one Machine would be downloaded on every connect. The guard
  stops the automatic offer only: an `upgrade` the user asked for with the button carries `retry` and
  is tried again, because the cause may have been the network or a full disk and the user has no other
  way to say "now".
- **Uninstall deletes by manifest.** Every apply records the files it wrote into a Config Dir
  (`outpostpath.ManifestFilename`). A Harness keeps its own state in the same directory: logins,
  history, files the user made. Uninstall removes the listed files, the manifest and the hash, then
  only directories that are empty. A Config Dir with no manifest, or one that does not parse, is left
  untouched and named in the output: deleting by guess could cost a login. An entry that names
  Machine-local state, a directory or a path behind a symlink is ignored, so a tampered manifest cannot
  widen the deletion.
- **Uninstall stops the service last.** An uninstall asked for by the server runs inside the service;
  the stop kills it, so everything that must happen is done and printed before.
- **One goroutine per shell reads the PTY, sends the output and then the exit.** Order on the wire comes
  from that single sender, not from a lock around several.
- **Harness CLIs are found on the login shell's `PATH`** (`ResolveLoginPath`). A service starts with a
  bare environment, and version managers add their directories in the shell's start files.
