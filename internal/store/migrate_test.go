package store

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/eternasuno/moon-feed/internal/store/migrations"
)

func TestMigrateAddsAuthRequiredToExistingScripts(t *testing.T) {
	dsn := fmt.Sprintf("file:/moonfeed-upgrade-%d?vfs=memdb&%s", memoryID.Add(1), sqlitePragmas)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}

	conn.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	upTo(t, conn, migrations.All()[:1])
	_, err = conn.ExecContext(t.Context(), `INSERT INTO scripts (id, name, code, status, created_at, updated_at)
		VALUES ('script', 'Existing', 'return {}', 'active', 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}

	db := DB{Write: conn}
	if err := db.migrate(t.Context()); err != nil {
		t.Fatal(err)
	}

	var authRequired int
	err = conn.QueryRowContext(t.Context(), `SELECT auth_required FROM scripts WHERE id = 'script'`).Scan(&authRequired)
	if err != nil {
		t.Fatal(err)
	}

	if authRequired != 0 {
		t.Errorf("auth_required = %d, want 0", authRequired)
	}
}

func upTo(t *testing.T, conn *sql.DB, all []*goose.Migration) {
	t.Helper()
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, nil,
		goose.WithDisableGlobalRegistry(true), goose.WithLogger(goose.NopLogger()), goose.WithGoMigrations(all...))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
}
