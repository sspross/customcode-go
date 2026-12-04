CREATE TABLE machine (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  hostname TEXT NOT NULL DEFAULT '',
  color TEXT NOT NULL DEFAULT '',
  credential_hash TEXT NOT NULL DEFAULT '',
  enrolled_at TEXT,
  last_seen_at TEXT,
  outpost_hash TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
) STRICT;

CREATE TABLE project (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  machine_id INTEGER REFERENCES machine (id) ON DELETE RESTRICT,
  remote_dir TEXT NOT NULL,
  color TEXT NOT NULL DEFAULT '',
  pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0, 1)),
  created_at TEXT NOT NULL
) STRICT;

CREATE INDEX project_machine_id ON project (machine_id);

CREATE TABLE session (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  project_id INTEGER NOT NULL UNIQUE REFERENCES project (id) ON DELETE CASCADE,
  layout TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(layout)),
  created_at TEXT NOT NULL
) STRICT;

CREATE TABLE terminal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id INTEGER NOT NULL REFERENCES session (id) ON DELETE CASCADE,
  created_at TEXT NOT NULL
) STRICT;

CREATE INDEX terminal_session_id ON terminal (session_id);
