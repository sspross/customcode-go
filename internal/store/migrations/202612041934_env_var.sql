CREATE TABLE env_var (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  value TEXT NOT NULL DEFAULT '',
  secret INTEGER NOT NULL DEFAULT 0 CHECK (secret IN (0, 1)),
  created_at TEXT NOT NULL
) STRICT;

CREATE TABLE env_var_project (
  env_var_id INTEGER NOT NULL REFERENCES env_var (id) ON DELETE CASCADE,
  project_id INTEGER NOT NULL REFERENCES project (id) ON DELETE CASCADE,
  PRIMARY KEY (env_var_id, project_id)
) STRICT, WITHOUT ROWID;

CREATE INDEX env_var_project_project_id ON env_var_project (project_id);
