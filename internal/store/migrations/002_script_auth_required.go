package migrations

import (
	"context"
	"database/sql"
)

const scriptAuthRequired = `ALTER TABLE scripts ADD COLUMN auth_required INTEGER NOT NULL DEFAULT 0;`

func scriptAuthRequiredUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, scriptAuthRequired)

	return err
}
