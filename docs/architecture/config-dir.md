# Config Dir

- **The store is the source of truth, not a checkout.** A Config Dir file is a row; a save changes the
  hash and reconciles every connected Machine. The files that ship with the server are embedded
  (`internal/agentconfig/tree`) and written into the store at every start, so a release can correct its
  own words to an agent; seeded files are written once per database and are the user's from then on.
- **One hash per Harness.** A payload is the Harness's own section over the shared one, and the section
  never enters a member name or the hash. An edit in one section moves only the hashes it reaches, and
  one failing apply on a Machine leaves the other Harnesses' directories and hashes alone.
- **Hash and tar come from one read** (`configpayload.Load`), so they cannot disagree. The Outpost never
  computes a hash: it stores the `hash` member and reports it back.
- **The hash is written last on the Machine**, after the overlay, the link and the settings merge
  (`applyOnce`). A hash on disk therefore means every step ran; a failure keeps the earlier hash and
  reports an error beside it, which is what reads as "failed".
- **The apply writes inside the Config Dir only.** It works through `os.Root`, so a link in the
  directory that leaves it fails the apply, and it skips every Machine-local path of the Harness facts
  (`configpath.IsMachineLocalFor`).
- **Skills are mirrored by manifest.** Under `skills/` the apply removes only files an earlier apply
  wrote and the payload no longer carries. A skill made on the Machine stays. The same manifest is what
  uninstall deletes by (`outpost.md`).
- **The rules over reported states are pure** (`internal/machinestate`): verdict, fitness and "needs a
  sync" depend on the Harness facts and the wire shape, nothing else. The server computes every verdict
  and the browser renders it; a test pins the package's imports.
- **The fitness that refuses a Terminal is the fitness the browser is shown.** A Machine with a pending
  or failed apply is refused a Terminal (409, and `RefuseSpawn` for a viewer). The Machine list and the
  status poll carry the same verdict with the same sentence (`FitnessOut`), read from the hello or the
  last `tools` report, so the SPA holds the action back instead of offering what the server refuses. It
  cannot be read from `tools`: that is null until the first probe finished, while the hello already
  said what is applied. A Machine that is not connected reads fit, because nothing is refused there.
- **One ownership answer for every surface.** `configstore.ReadOnlyReason` decides whether a path may be
  written and why not, for a write, for the file endpoint and for each row of the listing, so the
  editor never offers what the save would refuse.
- **Harness facts are code** (`internal/harness`). Both binaries import the one package, and a test
  fails a spawn variable, a Config Dir path or a login filename typed as a literal anywhere else.
