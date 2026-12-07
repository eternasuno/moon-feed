package store

import (
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"testing"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestDatabaseURI(t *testing.T) {
	path := "/data/moonfeed.db"
	legacy := url.URL{Scheme: "file", Path: path, RawQuery: sqlitePragmas}
	if got, want := databaseURI(path), legacy.String(); got != want {
		t.Errorf("databaseURI(%q) = %q, want %q", path, got, want)
	}

	path = "/data/with space/moonfeed.db"
	if got, want := databaseURI(path), "file:///data/with%20space/moonfeed.db?"+sqlitePragmas; got != want {
		t.Errorf("databaseURI(%q) = %q, want %q", path, got, want)
	}
}

func TestOpenCreatesStrictSchema(t *testing.T) {
	db := openStore(t)
	rows, err := db.Read.QueryContext(t.Context(), `
		SELECT name, strict FROM pragma_table_list
		WHERE schema = 'main' AND type = 'table' AND name NOT IN ('sqlite_schema', 'sqlite_sequence', 'goose_db_version')
		ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()
	want := []string{
		"cache_entries", "feeds", "jobs", "llm_calls", "outputs", "runs", "script_feeds", "scripts", "settings",
	}
	var names []string
	for rows.Next() {
		var name string
		var strict int
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}

		if strict != 1 {
			t.Errorf("table %s strict = %d, want 1", name, strict)
		}

		names = append(names, name)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(names, want) {
		t.Errorf("tables = %v, want %v", names, want)
	}
}

func TestForeignKeysRejectMissingScript(t *testing.T) {
	db := openStore(t)
	_, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, ?, ?, ?)`,
		"output", "missing", "<rss/>", "etag", 1)
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		t.Fatalf("insert output error = %v, want SQLite foreign key error", err)
	}

	if code := sqliteErr.Code(); code != sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		t.Errorf("insert output error = %v (code %d), want foreign key violation", err, code)
	}
}

func TestMigrateAppliesVersionOnce(t *testing.T) {
	db := openStore(t)
	const applied = `SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied = 1`
	if got := readInt(t, db, applied); got != 1 {
		t.Fatalf("initial migration count = %d, want 1", got)
	}

	if err := db.migrate(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := readInt(t, db, applied); got != 1 {
		t.Errorf("migration count after a second Up = %d, want 1", got)
	}
}

func TestOpenMemoryIsolatesStores(t *testing.T) {
	first := openStore(t)
	second := openStore(t)
	if _, err := first.Write.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?)`, "setting", "concurrency", "2"); err != nil {
		t.Fatal(err)
	}

	const count = `SELECT count(*) FROM settings`
	if got := readInt(t, first, count); got != 1 {
		t.Errorf("first store read pool sees %d rows, want 1", got)
	}

	if got := readInt(t, second, count); got != 0 {
		t.Errorf("second store sees %d rows, want 0", got)
	}
}

func TestWriteTxRollsBackOnError(t *testing.T) {
	db := openStore(t)
	abort := errors.New("abort settings write")
	err := db.WriteTx(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?)`, "setting", "concurrency", "2"); err != nil {
			t.Fatal(err)
		}

		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("WriteTx error = %v, want %v", err, abort)
	}

	if count := readInt(t, db, `SELECT count(*) FROM settings`); count != 0 {
		t.Errorf("settings has %d rows after rollback, want 0", count)
	}
}

func TestWriteTxRollsBackOnPanic(t *testing.T) {
	db := openStore(t)
	abort := "panic during settings write"
	func() {
		defer func() {
			if got := recover(); got != abort {
				t.Fatalf("WriteTx panic = %v, want %v", got, abort)
			}
		}()

		_ = db.WriteTx(t.Context(), func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?)`, "setting", "concurrency", "2"); err != nil {
				t.Fatal(err)
			}

			panic(abort)
		})
	}()

	if inUse := db.Write.Stats().InUse; inUse != 0 {
		t.Errorf("write pool has %d connections in use after panic, want 0", inUse)
	}

	if count := readInt(t, db, `SELECT count(*) FROM settings`); count != 0 {
		t.Errorf("settings has %d rows after panic, want 0", count)
	}
}

func openStore(t *testing.T) *DB {
	t.Helper()
	db, err := OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	return db
}

func readInt(t *testing.T, db *DB, query string) int {
	t.Helper()
	var value int
	if err := db.Read.QueryRowContext(t.Context(), query).Scan(&value); err != nil {
		t.Fatal(err)
	}

	return value
}
