CREATE TABLE skill_source (
  id INTEGER PRIMARY KEY,
  owner_repo TEXT NOT NULL UNIQUE,
  tracked_ref TEXT NOT NULL,
  imported_sha TEXT NOT NULL DEFAULT '',
  imported_at TEXT NOT NULL,
  picked_skill_names TEXT NOT NULL DEFAULT '[]'
) STRICT;

CREATE TABLE config_file (
  section TEXT NOT NULL,
  path TEXT NOT NULL,
  content TEXT NOT NULL,
  source_id INTEGER REFERENCES skill_source (id) ON DELETE CASCADE,
  PRIMARY KEY (section, path)
) STRICT, WITHOUT ROWID;

CREATE INDEX config_file_source_id ON config_file (source_id);
