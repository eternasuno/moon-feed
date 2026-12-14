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
		Concurrency: 2, DefaultIntervalMin: 60, DefaultMaxItems: 20,
		DefaultTimeoutSec: 600, DefaultMemoryMiB: 128, DefaultCacheMiB: 100,
		UserAgent: "Moonfeed/1.2.3", LLMTimeoutSec: 120,
	}
	assertSettings(t, svc.Get(), want)
	assertStoredSettings(t, readSettingsRows(t, db), want)
}

func TestLoadOverlaysStoredJSON(t *testing.T) {
	db := openSettingsStore(t)
	newID := ids.Sequence()
	_, err := db.Write.ExecContext(t.Context(), `INSERT INTO settings (id, key, value) VALUES (?, ?, ?), (?, ?, ?), (?, ?, ?)`,
		newID(), "concurrency", "7", newID(), "default_timeout_sec", "42",
		newID(), "llm_base_url", `"https://api.example/v1"`)
	if err != nil {
		t.Fatal(err)
	}

	before := readSettingsRows(t, db)
	svc := loadSettings(t, db, newID, "current")
	want := settings.Defaults("current")
	want.Concurrency = 7
	want.DefaultTimeoutSec = 42
	want.LLMBaseURL = "https://api.example/v1"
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
	want.DefaultTimeoutSec = 90
	want.UserAgent = "custom-agent/1.0"
	want.RSSAuthUsername = "reader"
	want.RSSAuthPassword = "rss-test-password"
	if err := svc.Save(t.Context(), want); err != nil {
		t.Fatal(err)
	}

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

func TestUpdateAppliesToLatestSavedSettings(t *testing.T) {
	db := openSettingsStore(t)
	svc := loadSettings(t, db, ids.Sequence(), "test")
	first := svc.Get()
	first.LLMAPIKey = "rotated-key"
	if err := svc.Save(t.Context(), first); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Update(t.Context(), func(current settings.Settings) settings.Settings {
		current.UserAgent = "updated-agent/1.0"
		current.LLMBaseURL = "https://api.example/v1"
		current.LLMModel = "test-model"

		return current
	})
	if err != nil {
		t.Fatal(err)
	}

	if got.LLMAPIKey != "rotated-key" || got.UserAgent != "updated-agent/1.0" {
		t.Fatalf("Update() = %+v, want rotated key kept and user agent changed", got)
	}

	assertSettings(t, svc.Get(), got)
	assertStoredSettings(t, readSettingsRows(t, db), got)
}

func TestSaveLLMRequirements(t *testing.T) {
	svc := loadSettings(t, openSettingsStore(t), ids.Sequence(), "test")
	v := svc.Get()
	if err := svc.Save(t.Context(), v); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ name, model, field string }{
		{"missing model and key", "", "llm_model"},
		{"blank model", " \t ", "llm_model"},
		{"missing key", "test-model", "llm_api_key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := v
			invalid.LLMBaseURL = "https://api.example/v1"
			invalid.LLMModel = tc.model
			assertValidationField(t, svc.Save(t.Context(), invalid), tc.field)
			assertSettings(t, svc.Get(), v)
		})
	}
}

func TestSaveDecisionRequirements(t *testing.T) {
	svc := loadSettings(t, openSettingsStore(t), ids.Sequence(), "test")
	v := svc.Get()
	for _, tc := range []struct{ name, model, key, field string }{
		{"missing model and key", "", "", "decision_model"},
		{"blank model", " \t ", "decision-key", "decision_model"},
		{"missing key", "jev-latest", "", "decision_api_key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := v
			invalid.DecisionURL = "https://api.example/decide"
			invalid.DecisionModel = tc.model
			invalid.DecisionAPIKey = tc.key
			assertValidationField(t, svc.Save(t.Context(), invalid), tc.field)
			assertSettings(t, svc.Get(), v)
		})
	}

	complete := v
	complete.DecisionURL = "https://api.example/decide"
	complete.DecisionModel = "jev-latest"
	complete.DecisionAPIKey = "decision-key"
	if err := svc.Save(t.Context(), complete); err != nil {
		t.Fatal(err)
	}
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	db := openSettingsStore(t)
	svc := loadSettings(t, db, ids.Sequence(), "test")
	before := readSettingsRows(t, db)
	want := svc.Get()
	invalid := want
	invalid.DefaultTimeoutSec = 3601
	assertValidationField(t, svc.Save(t.Context(), invalid), "default_timeout_sec")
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
	changed.DefaultTimeoutSec++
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
