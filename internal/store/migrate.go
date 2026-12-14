package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	"github.com/eternasuno/moon-feed/internal/store/migrations"
)

func (db *DB) migrate(ctx context.Context) error {
	if err := runMigrations(ctx, db.Write, migrations.All()); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}

func runMigrations(ctx context.Context, conn *sql.DB, all []*goose.Migration) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, nil,
		goose.WithDisableGlobalRegistry(true),
		goose.WithLogger(goose.NopLogger()),
		goose.WithGoMigrations(all...),
	)
	if err != nil {
		return err
	}

	_, err = provider.Up(ctx)

	return err
}
