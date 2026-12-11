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

func TestMigrateAddsAPITokensToExistingStore(t *testing.T) {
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

	ctx := t.Context()
	upTo(t, conn, migrations.All()[:2])
	_, err = conn.ExecContext(ctx, `INSERT INTO feeds (id, name, url, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		"feed", "Existing feed", "https://example.com/feed", 1, 1)
	if err != nil {
		t.Fatal(err)
	}

	_, err = conn.ExecContext(ctx, `INSERT INTO scripts (id, name, code, status, created_at, updated_at, auth_required)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, "script", "Existing script", "return {}", "active", 2, 2, 1)
	if err != nil {
		t.Fatal(err)
	}

	db := DB{Write: conn}
	if err := db.migrate(ctx); err != nil {
		t.Fatal(err)
	}

	var feedName, feedURL string
	if err := conn.QueryRowContext(ctx, `SELECT name, url FROM feeds WHERE id = ?`, "feed").Scan(&feedName, &feedURL); err != nil {
		t.Fatal(err)
	}

	if feedName != "Existing feed" || feedURL != "https://example.com/feed" {
		t.Errorf("existing feed = %q, %q", feedName, feedURL)
	}

	var scriptName, code string
	var authRequired int
	if err := conn.QueryRowContext(ctx, `SELECT name, code, auth_required FROM scripts WHERE id = ?`, "script").
		Scan(&scriptName, &code, &authRequired); err != nil {
		t.Fatal(err)
	}

	if scriptName != "Existing script" || code != "return {}" || authRequired != 1 {
		t.Errorf("existing script = %q, %q, auth_required %d", scriptName, code, authRequired)
	}

	var count int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM api_tokens`).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Errorf("api_tokens count = %d, want 0", count)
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
