package migrations

import (
	"context"
	"database/sql"
)

const runsSchema = `CREATE TABLE runs (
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
`

func runsUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, runsSchema)

	return err
}
