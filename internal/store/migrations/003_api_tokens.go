package migrations

import (
	"context"
	"database/sql"
)

const apiTokens = `CREATE TABLE api_tokens (
  id           TEXT    PRIMARY KEY,
  name         TEXT    NOT NULL,
  token_hash   TEXT    NOT NULL UNIQUE,
  hint         TEXT    NOT NULL,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER,
  last_used_at INTEGER
) STRICT;`

func apiTokensUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, apiTokens)

	return err
}
