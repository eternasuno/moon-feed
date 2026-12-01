package store_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/store"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestOpenCreatesStrictSchema(t *testing.T) {
	db := openStore(t, t.TempDir())
	rows, err := db.Read.QueryContext(t.Context(), `
		SELECT name, strict FROM pragma_table_list
		WHERE schema = 'main' AND type = 'table' AND name <> 'sqlite_schema'
		ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()
	want := []string{
		"feed_processors", "feed_sources", "feed_state", "feeds", "jobs",
		"output_items", "settings", "tracked_items",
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

func TestForeignKeysRejectMissingTrackedItem(t *testing.T) {
	db := openStore(t, t.TempDir())
	_, err := db.Write.ExecContext(t.Context(), `
		INSERT INTO jobs (id, tracked_item_id, input_json, created_at) VALUES (?, ?, ?, ?)`,
		"job", "missing", "{}", 1)
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		t.Fatalf("insert job error = %v, want SQLite foreign key error", err)
	}

	if code := sqliteErr.Code(); code != sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		t.Errorf("insert job error = %v (code %d), want foreign key violation", err, code)
	}
}

func TestDeletingFeedCascades(t *testing.T) {
	db := openStore(t, t.TempDir())
	execWrite(t, db, `INSERT INTO feeds VALUES (?, ?, ?, ?, ?, ?)`, "feed", "Feed", "{}", "{}", 1, 1)
	execWrite(t, db, `INSERT INTO tracked_items VALUES (?, ?, ?, ?)`, "tracked", "feed", "entry", 0)
	execWrite(t, db, `
		INSERT INTO jobs (id, tracked_item_id, input_json, created_at) VALUES (?, ?, ?, ?)`,
		"job", "tracked", "{}", 1)
	execWrite(t, db, `
		INSERT INTO output_items (id, tracked_item_id, status, item_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "output", "tracked", "ok", "{}", 1, 1)

	execWrite(t, db, `DELETE FROM feeds WHERE id = ?`, "feed")

	queries := map[string]string{
		"tracked_items": `SELECT count(*) FROM tracked_items`,
		"jobs":          `SELECT count(*) FROM jobs`,
		"output_items":  `SELECT count(*) FROM output_items`,
	}
	for table, query := range queries {
		if count := readInt(t, db, query); count != 0 {
			t.Errorf("%s has %d rows after feed deletion, want 0", table, count)
		}
	}
}

func TestOpenLocksDirectoryAndMigratesOnce(t *testing.T) {
	dir := t.TempDir()
	db := openStore(t, dir)
	version := readInt(t, db, `PRAGMA user_version`)
	if version != 1 {
		t.Fatalf("initial user_version = %d, want 1", version)
	}

	second, err := store.Open(t.Context(), dir)
	if err == nil {
		t.Cleanup(func() { _ = second.Close() })
		t.Fatal("second Open succeeded while the first store held the lock")
	}

	if !strings.Contains(err.Error(), "another instance") {
		t.Errorf("second Open error = %v, want an error mentioning another instance", err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := openStore(t, dir)
	if got := readInt(t, reopened, `PRAGMA user_version`); got != version {
		t.Errorf("reopened user_version = %d, want %d", got, version)
	}
}

func TestOpenSetsPermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	dbPath := filepath.Join(dir, "moonfeed.db")
	db := openStore(t, dir)
	assertMode(t, dir, 0o700)
	assertMode(t, dbPath, 0o600)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(dbPath, 0o644); err != nil {
		t.Fatal(err)
	}

	openStore(t, dir)
	assertMode(t, dbPath, 0o600)
}

func TestWriteTxRollsBackOnError(t *testing.T) {
	db := openStore(t, t.TempDir())
	abort := errors.New("abort settings write")
	err := db.WriteTx(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(t.Context(), `INSERT INTO settings VALUES (?, ?, ?)`, "settings", "{}", 1); err != nil {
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
	db := openStore(t, t.TempDir())
	abort := "panic during settings write"
	func() {
		defer func() {
			if got := recover(); got != abort {
				t.Fatalf("WriteTx panic = %v, want %v", got, abort)
			}
		}()

		_ = db.WriteTx(t.Context(), func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(t.Context(), `INSERT INTO settings VALUES (?, ?, ?)`, "settings", "{}", 1); err != nil {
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

func openStore(t *testing.T, dir string) *store.DB {
	t.Helper()
	db, err := store.Open(t.Context(), dir)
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

func execWrite(t *testing.T, db *store.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func readInt(t *testing.T, db *store.DB, query string) int {
	t.Helper()
	var value int
	err := db.ReadTx(t.Context(), func(tx *sql.Tx) error {
		return tx.QueryRowContext(t.Context(), query).Scan(&value)
	})
	if err != nil {
		t.Fatal(err)
	}

	return value
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %04o, want %04o", path, got, want)
	}
}
