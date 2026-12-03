package migrations

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestGlobalDefaultsKeepsValuesAndAllowsNull(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", "file:global-defaults?mode=memory&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	inTx(t, db, initUp, runsUp, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO subscriptions (id, name, url, max_items, created_at, updated_at) VALUES ('s', 'S', 'u', 15, 0, 0);
			INSERT INTO scripts (id, name, code, interval_min, created_at, updated_at) VALUES ('p', 'P', '', 30, 0, 0);
			INSERT INTO script_subscriptions (id, script_id, subscription_id, created_at) VALUES ('x', 'p', 's', 0);`)

		return err
	}, globalDefaultsUp)

	var maxItems, interval int
	err = db.QueryRowContext(ctx, `SELECT (SELECT max_items FROM subscriptions), (SELECT interval_min FROM scripts)`).
		Scan(&maxItems, &interval)
	if err != nil || maxItems != 15 || interval != 30 {
		t.Fatalf("migrated values = %d, %d (%v), want 15, 30", maxItems, interval, err)
	}

	_, err = db.ExecContext(ctx, `UPDATE subscriptions SET max_items = NULL; UPDATE scripts SET interval_min = NULL`)
	if err != nil {
		t.Fatalf("set NULL defaults: %v", err)
	}

	if _, err := db.ExecContext(ctx, `UPDATE scripts SET interval_min = 'x'`); err == nil {
		t.Error("STRICT typing lost: text stored in interval_min")
	}
}

func inTx(t *testing.T, db *sql.DB, steps ...func(context.Context, *sql.Tx) error) {
	t.Helper()
	for _, step := range steps {
		tx, err := db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}

		if err := step(t.Context(), tx); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}
