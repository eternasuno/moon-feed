package settings_test

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestLoadInsertsDefaults(t *testing.T) {
	db := openSettingsStore(t)
	svc := loadSettings(t, db, ids.Sequence(), "1.2.3")
	want := settings.Settings{
		Concurrency: 2, MinIntervalMin: 15, DefaultIntervalMin: 60, DefaultMaxItems: 20,
		RunDeadlineSec: 600, MaxInputBytes: 32 << 20, MaxOutputBytes: 8 << 20,
		UserAgent: "Moonfeed/1.2.3", FetchTimeoutSec: 30, MaxBodyBytes: 5 << 20,
		CacheMaxEntryBytes: 1 << 20, CacheMaxEntries: 10_000, CacheMaxTotalBytes: 100 << 20,
		LLMTimeoutSec: 120, LLMDefaultMaxTokens: 1024, LLMMaxTokensCap: 8192,
	}
	assertSettings(t, svc.Get(), want)
	assertStoredSettings(t, readSettingsRows(t, db), want)
}

func TestLoadOverlaysStoredJSON(t *testing.T) {
	db := openSettingsStore(t)
	newID := ids.Sequence()
	_, err := db.Write.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?), (?, ?, ?)`,
		newID(), "concurrency", "7", newID(), "fetch_timeout_sec", "42")
	if err != nil {
		t.Fatal(err)
	}

	before := readSettingsRows(t, db)
	svc := loadSettings(t, db, newID, "current")
	want := settings.Defaults("current")
	want.Concurrency = 7
	want.FetchTimeoutSec = 42
	assertSettings(t, svc.Get(), want)
	after := readSettingsRows(t, db)
	assertStoredSettings(t, after, want)
	for key, row := range before {
		if after[key] != row {
			t.Errorf("stored row for %q = %+v, want %+v", key, after[key], row)
		}
	}
}

func TestLoadRejectsInvalidStoredSettings(t *testing.T) {
	db := openSettingsStore(t)
	newID := ids.Sequence()
	_, err := db.Write.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?)`,
		newID(), "concurrency", "0")
	if err != nil {
		t.Fatal(err)
	}

	svc, err := settings.Load(t.Context(), db, newID, "test")
	assertValidationField(t, err, "concurrency")
	if svc != nil {
		t.Fatal("Load returned a service with invalid settings")
	}
}

func TestSavePersistsAndPublishes(t *testing.T) {
	db := openSettingsStore(t)
	newID := ids.Sequence()
	svc := loadSettings(t, db, newID, "original")
	before := readSettingsRows(t, db)
	want := svc.Get()
	want.DefaultMaxItems = 100
	want.FetchTimeoutSec = 90
	if err := svc.Save(t.Context(), want); err != nil {
		t.Fatal(err)
	}

	got := svc.Get()
	assertSettings(t, got, want)
	got.DefaultMaxItems++
	assertSettings(t, svc.Get(), want)
	after := readSettingsRows(t, db)
	assertStoredSettings(t, after, want)
	for key, row := range before {
		if after[key].id != row.id {
			t.Errorf("saved id for %q = %q, want %q", key, after[key].id, row.id)
		}
	}

	reloaded := loadSettings(t, db, newID, "new-version")
	assertSettings(t, reloaded.Get(), want)
	assertSameRows(t, readSettingsRows(t, db), after)
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	db := openSettingsStore(t)
	svc := loadSettings(t, db, ids.Sequence(), "test")
	before := readSettingsRows(t, db)
	want := svc.Get()
	invalid := want
	invalid.FetchTimeoutSec = 301
	assertValidationField(t, svc.Save(t.Context(), invalid), "fetch_timeout_sec")
	assertSettings(t, svc.Get(), want)
	assertSameRows(t, readSettingsRows(t, db), before)
}

func TestSaveKeepsSnapshotOnWriteFailure(t *testing.T) {
	db := openSettingsStore(t)
	svc := loadSettings(t, db, ids.Sequence(), "test")
	before := readSettingsRows(t, db)
	want := svc.Get()
	_, err := db.Write.ExecContext(t.Context(), `CREATE TRIGGER reject_settings_update BEFORE UPDATE ON settings
		WHEN NEW.key = 'user_agent'
		BEGIN SELECT RAISE(ABORT, 'settings update rejected'); END`)
	if err != nil {
		t.Fatal(err)
	}

	changed := want
	changed.FetchTimeoutSec++
	changed.UserAgent = "different"
	if err := svc.Save(t.Context(), changed); err == nil {
		t.Fatal("Save() succeeded despite the rejected update")
	}

	assertSettings(t, svc.Get(), want)
	assertSameRows(t, readSettingsRows(t, db), before)
}

func openSettingsStore(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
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

func loadSettings(t *testing.T, db *store.DB, newID ids.NewID, version string) *settings.Service {
	t.Helper()
	svc, err := settings.Load(t.Context(), db, newID, version)
	if err != nil {
		t.Fatal(err)
	}

	return svc
}

type settingsRow struct {
	id        string
	valueJSON string
}

func readSettingsRows(t *testing.T, db *store.DB) map[string]settingsRow {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), `SELECT id, key, value FROM settings`)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()
	result := make(map[string]settingsRow)
	for rows.Next() {
		var key string
		var row settingsRow
		if err := rows.Scan(&row.id, &key, &row.valueJSON); err != nil {
			t.Fatal(err)
		}

		if row.id == "" {
			t.Fatalf("settings row for %q has an empty id", key)
		}

		result[key] = row
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return result
}

func assertStoredSettings(t *testing.T, rows map[string]settingsRow, want settings.Settings) {
	t.Helper()
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	var expected map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &expected); err != nil {
		t.Fatal(err)
	}

	if len(rows) != len(expected) {
		t.Fatalf("settings row count = %d, want %d", len(rows), len(expected))
	}

	for key, value := range expected {
		if row, found := rows[key]; !found || row.valueJSON != string(value) {
			t.Errorf("stored value for %q = %q, want %s", key, row.valueJSON, value)
		}
	}
}

func assertSameRows(t *testing.T, got, want map[string]settingsRow) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Fatalf("settings rows = %+v, want %+v", got, want)
	}
}

func assertSettings(t *testing.T, got, want settings.Settings) {
	t.Helper()
	if got != want {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}
}
