CREATE TABLE notebook_item (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT NOT NULL CHECK (type IN ('todo', 'prompt')),
  title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
  body TEXT NOT NULL DEFAULT '',
  done INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
  todo_position INTEGER,
  project_id INTEGER REFERENCES project (id) ON DELETE CASCADE,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((type = 'todo') = (todo_position IS NOT NULL))
) STRICT;

CREATE INDEX notebook_item_project_id ON notebook_item (project_id);
