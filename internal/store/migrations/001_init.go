package migrations

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"
)

const initSchema = `CREATE TABLE subscriptions (
  id          TEXT    PRIMARY KEY,
  name        TEXT    NOT NULL,
  url         TEXT    NOT NULL,
  max_items   INTEGER NOT NULL,
  created_at  INTEGER NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE scripts (
  id                TEXT    PRIMARY KEY,
  name              TEXT    NOT NULL,
  code              TEXT    NOT NULL,
  interval_min      INTEGER NOT NULL,
  next_run_at       INTEGER,
  last_started_at   INTEGER,
  last_finished_at  INTEGER,
  last_status       TEXT,
  last_error        TEXT    NOT NULL DEFAULT '',
  last_logs         TEXT    NOT NULL DEFAULT '[]',
  last_success_at   INTEGER,
  created_at        INTEGER NOT NULL,
  updated_at        INTEGER NOT NULL
) STRICT;
CREATE INDEX scripts_due ON scripts(next_run_at) WHERE next_run_at IS NOT NULL;

CREATE TABLE script_subscriptions (
  id               TEXT    PRIMARY KEY,
  script_id        TEXT    NOT NULL REFERENCES scripts(id) ON DELETE CASCADE,
  subscription_id  TEXT    NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
  created_at       INTEGER NOT NULL,
  UNIQUE (script_id, subscription_id)
) STRICT;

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
  size         INTEGER NOT NULL,
  last_run_id  TEXT    NOT NULL,
  created_at   INTEGER NOT NULL,
  UNIQUE (script_id, key)
) STRICT;
CREATE INDEX cache_entries_script_size ON cache_entries(script_id, size);

CREATE TABLE settings (
  id     TEXT PRIMARY KEY,
  key    TEXT NOT NULL UNIQUE,
  value  TEXT NOT NULL
) STRICT;

CREATE TABLE llm_usage (
  id      TEXT    PRIMARY KEY,
  day     TEXT    NOT NULL UNIQUE,
  tokens  INTEGER NOT NULL
) STRICT;
`

// All lists every migration in order; append new ones with the next version.
func All() []*goose.Migration {
	return []*goose.Migration{
		goose.NewGoMigration(1, &goose.GoFunc{RunTx: initUp}, nil),
		goose.NewGoMigration(2, &goose.GoFunc{RunTx: runsUp}, nil),
		goose.NewGoMigration(3, &goose.GoFunc{RunTx: globalDefaultsUp}, nil),
	}
}

func initUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, initSchema)

	return err
}
