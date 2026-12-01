package settings_test

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestLoadInsertsDefaults(t *testing.T) {
	db, c := openSettingsStore(t)
	svc := loadSettings(t, db, c, ids.Sequence(), "1.2.3")
	want := settings.Settings{
		Global: settings.Global{
			WorkerConcurrency:       2,
			MinFetchIntervalMin:     15,
			DefaultFetchIntervalMin: 60,
			DefaultRetention:        50,
		},
		Fetch: settings.Fetch{
			UserAgent:    "Moonfeed/1.2.3",
			TimeoutSec:   30,
			MaxBodyBytes: 5 << 20,
		},
	}
	assertSettings(t, svc.Get(), want)
	row := readSettingsRow(t, db)
	assertSettings(t, row.decode(t), want)
	if row.updatedAt != clock.Millis(c.Now()) {
		t.Fatalf("updated_at = %d, want %d", row.updatedAt, clock.Millis(c.Now()))
	}
}

func TestLoadOverlaysStoredJSON(t *testing.T) {
	db, c := openSettingsStore(t)
	newID := ids.Sequence()
	loadSettings(t, db, c, newID, "original")
	const partial = `{"global":{"worker_concurrency":7},"fetch":{"timeout_sec":42}}`
	err := db.WriteTx(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `UPDATE settings SET value_json = ?`, partial)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	before := readSettingsRow(t, db)
	c.Advance(time.Minute)
	svc := loadSettings(t, db, c, newID, "current")
	want := settings.Defaults("current")
	want.Global.WorkerConcurrency = 7
	want.Fetch.TimeoutSec = 42
	assertSettings(t, svc.Get(), want)
	assertSameRow(t, readSettingsRow(t, db), before)
}

func TestSavePersistsAndPublishes(t *testing.T) {
	db, c := openSettingsStore(t)
	newID := ids.Sequence()
	svc := loadSettings(t, db, c, newID, "original")
	before := readSettingsRow(t, db)
	want := svc.Get()
	want.Global.DefaultRetention = 100
	want.Fetch.TimeoutSec = 90
	c.Advance(time.Minute)
	if err := svc.Save(t.Context(), want); err != nil {
		t.Fatal(err)
	}

	got := svc.Get()
	assertSettings(t, got, want)
	got.Global.DefaultRetention++
	assertSettings(t, svc.Get(), want)
	row := readSettingsRow(t, db)
	assertSettings(t, row.decode(t), want)
	if row.id != before.id || row.updatedAt != clock.Millis(c.Now()) {
		t.Fatalf("saved id/timestamp = %q/%d, want %q/%d", row.id, row.updatedAt, before.id, clock.Millis(c.Now()))
	}

	reloaded := loadSettings(t, db, c, newID, "new-version")
	assertSettings(t, reloaded.Get(), want)
	assertSameRow(t, readSettingsRow(t, db), row)
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	db, c := openSettingsStore(t)
	svc := loadSettings(t, db, c, ids.Sequence(), "test")
	before := readSettingsRow(t, db)
	want := svc.Get()
	invalid := want
	invalid.Fetch.TimeoutSec = 111
	c.Advance(time.Minute)
	assertValidationField(t, svc.Save(t.Context(), invalid), "fetch.timeout_sec")
	assertSettings(t, svc.Get(), want)
	assertSameRow(t, readSettingsRow(t, db), before)
}

func TestSaveKeepsSnapshotOnWriteFailure(t *testing.T) {
	db, c := openSettingsStore(t)
	svc := loadSettings(t, db, c, ids.Sequence(), "test")
	before := readSettingsRow(t, db)
	want := svc.Get()
	err := db.WriteTx(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `CREATE TRIGGER reject_settings_update BEFORE UPDATE ON settings
			BEGIN SELECT RAISE(ABORT, 'settings update rejected'); END`)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	changed := want
	changed.Fetch.TimeoutSec++
	if err := svc.Save(t.Context(), changed); err == nil {
		t.Fatal("Save() succeeded despite the rejected update")
	}

	assertSettings(t, svc.Get(), want)
	assertSameRow(t, readSettingsRow(t, db), before)
}

func openSettingsStore(t *testing.T) (*store.DB, *clock.Fake) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	return db, clock.NewFake(time.UnixMilli(1_700_000_000_123))
}

func loadSettings(t *testing.T, db *store.DB, c clock.Clock, newID ids.NewID, version string) *settings.Service {
	t.Helper()
	svc, err := settings.Load(t.Context(), db, c, newID, version)
	if err != nil {
		t.Fatal(err)
	}

	return svc
}

type settingsRow struct {
	id        string
	valueJSON string
	updatedAt int64
}

func readSettingsRow(t *testing.T, db *store.DB) settingsRow {
	t.Helper()
	var row settingsRow
	var count int
	err := db.ReadTx(t.Context(), func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(t.Context(), `SELECT count(*) FROM settings`).Scan(&count); err != nil {
			return err
		}

		if count != 1 {
			return nil
		}

		return tx.QueryRowContext(t.Context(), `SELECT id, value_json, updated_at FROM settings`).
			Scan(&row.id, &row.valueJSON, &row.updatedAt)
	})
	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("settings row count = %d, want 1", count)
	}

	if row.id == "" {
		t.Fatal("settings row has an empty id")
	}

	return row
}

func (r settingsRow) decode(t *testing.T) settings.Settings {
	t.Helper()
	var value settings.Settings
	if err := json.Unmarshal([]byte(r.valueJSON), &value); err != nil {
		t.Fatal(err)
	}

	return value
}

func assertSameRow(t *testing.T, got, want settingsRow) {
	t.Helper()
	if got != want {
		t.Fatalf("settings row = %+v, want %+v", got, want)
	}
}

func assertSettings(t *testing.T, got, want settings.Settings) {
	t.Helper()
	if got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
}
