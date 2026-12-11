package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

const initSchema = `CREATE TABLE feeds (
  id          TEXT    PRIMARY KEY,
  name        TEXT    NOT NULL,
  url         TEXT    NOT NULL,
  max_items   INTEGER,
  created_at  INTEGER NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE scripts (
  id            TEXT    PRIMARY KEY,
  name          TEXT    NOT NULL,
  code          TEXT    NOT NULL,
  status        TEXT    NOT NULL,
  interval_min  INTEGER,
  timeout_sec   INTEGER,
  memory_mib    INTEGER,
  cache_mib     INTEGER,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
) STRICT;

CREATE TABLE script_feeds (
  id          TEXT    PRIMARY KEY,
  script_id   TEXT    NOT NULL REFERENCES scripts(id) ON DELETE CASCADE,
  feed_id     TEXT    NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
  created_at  INTEGER NOT NULL,
  UNIQUE (script_id, feed_id)
) STRICT;
CREATE INDEX script_feeds_feed ON script_feeds(feed_id);

CREATE TABLE jobs (
  id               TEXT    PRIMARY KEY,
  script_id        TEXT    NOT NULL UNIQUE REFERENCES scripts(id) ON DELETE CASCADE,
  state            TEXT    NOT NULL,
  run_id           TEXT,
  started_at       INTEGER,
  next_run_at      INTEGER,
  last_success_at  INTEGER
) STRICT;
CREATE INDEX jobs_due ON jobs(next_run_at, script_id) WHERE next_run_at IS NOT NULL;

CREATE TABLE runs (
  id           TEXT    PRIMARY KEY,
  script_id    TEXT    NOT NULL REFERENCES scripts(id) ON DELETE CASCADE,
  started_at   INTEGER NOT NULL,
  finished_at  INTEGER NOT NULL,
  status       TEXT    NOT NULL,
  error        TEXT    NOT NULL,
  logs         TEXT    NOT NULL,
  item_count   INTEGER
) STRICT;
CREATE INDEX runs_script_started ON runs(script_id, started_at DESC, id DESC);

CREATE TABLE outputs (
  id         TEXT    PRIMARY KEY,
  script_id  TEXT    NOT NULL UNIQUE REFERENCES scripts(id) ON DELETE CASCADE,
  xml        TEXT    NOT NULL,
  etag       TEXT    NOT NULL,
  built_at   INTEGER NOT NULL
) STRICT;

CREATE TABLE cache_entries (
  id           TEXT    PRIMARY KEY,
  script_id    TEXT    NOT NULL REFERENCES scripts(id) ON DELETE CASCADE,
  key          TEXT    NOT NULL,
  value        TEXT    NOT NULL,
  size_bytes   INTEGER NOT NULL,
  last_run_id  TEXT    NOT NULL,
  created_at   INTEGER NOT NULL,
  UNIQUE (script_id, key)
) STRICT;
CREATE INDEX cache_entries_size ON cache_entries(script_id, key, size_bytes);

CREATE TABLE settings (
  id     TEXT PRIMARY KEY,
  key    TEXT NOT NULL UNIQUE,
  value  TEXT NOT NULL
) STRICT;

CREATE TABLE llm_calls (
  id             TEXT    PRIMARY KEY,
  script_id      TEXT    REFERENCES scripts(id) ON DELETE SET NULL,
  model          TEXT    NOT NULL,
  status         TEXT    NOT NULL,
  error          TEXT    NOT NULL,
  input_tokens   INTEGER,
  output_tokens  INTEGER,
  called_at      INTEGER NOT NULL
) STRICT;
CREATE INDEX llm_calls_called_at ON llm_calls(called_at);
CREATE INDEX llm_calls_script ON llm_calls(script_id) WHERE script_id IS NOT NULL;
`

// All lists every migration in order. Applied migrations are never edited; schema changes add a new one.
func All() []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(1, &goose.GoFunc{RunTx: initUp}, nil),
		goose.NewGoMigration(2, &goose.GoFunc{RunTx: scriptAuthRequiredUp}, nil),
		goose.NewGoMigration(3, &goose.GoFunc{RunTx: apiTokensUp}, nil),
	}
}

func initUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, initSchema)

	return err
}
