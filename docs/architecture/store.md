# Store

- **SQLite in one file in the data directory.** One server, one user, one process: a backup is a file
  copy and an install needs no database service. `internal/store` is the only importer of the driver.
- **A migration is named by the UTC minute it was written**, not by a sequence number. Applied
  migrations are tracked by name (`schema_migration`), so one merged later with an earlier stamp still
  runs, and two branches never fight over the next number or a shared index file.
- **A merged migration is never edited.** A database that already ran it would differ from a fresh one.
- **A database newer than the binary is refused** (`store.ErrDatabaseNewerThanBinary`). There is no
  rollback of a migration; an older binary writing into a newer schema would corrupt it quietly.
- **A backup is written before pending migrations run** (`store.BackupDirectoryName`), named after the
  version that last wrote the file. Going back is copying that file and starting the old binary.
- **Every write transaction starts as a write** (`BEGIN IMMEDIATE`). A transaction that reads first and
  upgrades later can fail on a busy database after its work is done; taking the write lock at the start
  makes writers queue instead.
- **Live state is not stored.** Connections, PTYs, Agent State, Telemetry and reports from a Machine
  live in memory against the connection and are restated by the Outpost after a reconnect, so a row
  can never claim something about a Machine that is no longer true.
