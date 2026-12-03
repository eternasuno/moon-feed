package migrations

import (
	"context"
	"database/sql"
)

// globalDefaultsSchema makes scripts.interval_min and subscriptions.max_items nullable; NULL follows the global
// default setting. Existing rows keep their explicit values.
const globalDefaultsSchema = `ALTER TABLE scripts ADD COLUMN interval_min_next INTEGER;
UPDATE scripts SET interval_min_next = interval_min;
ALTER TABLE scripts DROP COLUMN interval_min;
ALTER TABLE scripts RENAME COLUMN interval_min_next TO interval_min;

ALTER TABLE subscriptions ADD COLUMN max_items_next INTEGER;
UPDATE subscriptions SET max_items_next = max_items;
ALTER TABLE subscriptions DROP COLUMN max_items;
ALTER TABLE subscriptions RENAME COLUMN max_items_next TO max_items;
`

func globalDefaultsUp(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, globalDefaultsSchema)

	return err
}
