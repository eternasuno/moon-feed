package store

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrations embed.FS

type migration struct {
	version int64
	name    string
}

func (db *DB) migrate(ctx context.Context) error {
	var current int64
	if err := db.Write.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read SQLite schema version: %w", err)
	}

	ordered, err := orderedMigrations()
	if err != nil {
		return err
	}

	for _, migration := range ordered {
		if migration.version <= current {
			continue
		}

		if err := db.applyMigration(ctx, migration); err != nil {
			return fmt.Errorf("apply migration %s: %w", migration.name, err)
		}
	}

	return nil
}

func orderedMigrations() ([]migration, error) {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return nil, fmt.Errorf("list embedded migrations: %w", err)
	}

	ordered := make([]migration, 0, len(names))
	versions := make(map[int64]string, len(names))
	for _, name := range names {
		prefix, _, found := strings.Cut(path.Base(name), "_")
		version, err := strconv.ParseInt(prefix, 10, 32)
		if !found || err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration filename %q", name)
		}

		if previous, exists := versions[version]; exists {
			return nil, fmt.Errorf("migrations %q and %q share version %d", previous, name, version)
		}

		versions[version] = name
		ordered = append(ordered, migration{version: version, name: name})
	}

	slices.SortFunc(ordered, func(a, b migration) int { return cmp.Compare(a.version, b.version) })

	return ordered, nil
}

func (db *DB) applyMigration(ctx context.Context, migration migration) error {
	schema, err := migrations.ReadFile(migration.name)
	if err != nil {
		return err
	}

	return db.WriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, string(schema)); err != nil {
			return err
		}

		// SQLite PRAGMA assignments do not accept bind parameters.
		_, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.FormatInt(migration.version, 10))

		return err
	})
}
