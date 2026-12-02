package cache_test

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestInsertAndLookup(t *testing.T) {
	s := openCache(t)
	scriptID := createScript(t, s)
	runID := s.NewID()
	assertLookup(t, s, scriptID, "key", "", false)
	assertInsert(t, s, scriptID, runID, "key", `false`, true)
	assertLookup(t, s, scriptID, "key", `false`, true)
	assertLookup(t, s, createScript(t, s), "key", "", false)
}

func TestInsertCapacity(t *testing.T) {
	for _, tc := range []struct {
		name       string
		maxEntries int
		maxBytes   int
	}{
		{name: "entry limit", maxEntries: 1, maxBytes: 100},
		{name: "byte limit", maxEntries: 10, maxBytes: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openCache(t)
			v := s.Settings.Get()
			v.CacheMaxEntries = tc.maxEntries
			v.CacheMaxTotalBytes = tc.maxBytes
			if err := s.Settings.Save(t.Context(), v); err != nil {
				t.Fatal(err)
			}

			scriptID := createScript(t, s)
			runID := s.NewID()
			assertInsert(t, s, scriptID, runID, "key", `"é"`, true)
			assertInsert(t, s, scriptID, runID, "new", `0`, false)
			assertLookup(t, s, scriptID, "new", "", false)
			assertInsert(t, s, createScript(t, s), runID, "new", `0`, true)
			assertLookup(t, s, scriptID, "key", `"é"`, true)
			assertInsert(t, s, scriptID, s.NewID(), "key", `null`, true)
			assertLookup(t, s, scriptID, "key", `null`, true)
		})
	}
}

func TestInsertAfterScriptDeletion(t *testing.T) {
	s := openCache(t)
	scriptID := createScript(t, s)
	runID := s.NewID()
	deleteScript(t, s, scriptID)
	assertInsert(t, s, scriptID, runID, "key", `0`, false)
	assertLookup(t, s, scriptID, "key", "", false)
}

func TestScriptDeletionCascades(t *testing.T) {
	s := openCache(t)
	scriptID := createScript(t, s)
	assertInsert(t, s, scriptID, s.NewID(), "key", `0`, true)
	deleteScript(t, s, scriptID)
	assertLookup(t, s, scriptID, "key", "", false)
}

func TestMarkAndSweep(t *testing.T) {
	s := openCache(t)
	scriptID := createScript(t, s)
	otherID := createScript(t, s)
	oldRunID, runID := s.NewID(), s.NewID()
	key := `key'with"quotes?`
	assertInsert(t, s, scriptID, oldRunID, key, `1`, true)
	assertInsert(t, s, scriptID, oldRunID, "stale", `2`, true)
	assertInsert(t, s, scriptID, runID, "new", `3`, true)
	assertInsert(t, s, otherID, oldRunID, "stale", `4`, true)

	touched := make([]string, 2001)
	for i := range touched {
		touched[i] = fmt.Sprintf("absent-%d", i)
	}

	touched[len(touched)-1] = key
	sweep(t, s, scriptID, runID, touched)
	assertLookup(t, s, scriptID, key, `1`, true)
	assertLookup(t, s, scriptID, "new", `3`, true)
	assertLookup(t, s, scriptID, "stale", "", false)
	assertLookup(t, s, otherID, "stale", `4`, true)

	sweep(t, s, scriptID, runID, nil)
	assertLookup(t, s, scriptID, key, `1`, true)
	assertLookup(t, s, scriptID, "new", `3`, true)
}

func openCache(t *testing.T) *cache.Store {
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
	newID := ids.Sequence()
	service, err := settings.Load(t.Context(), db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	return &cache.Store{DB: db, Settings: service, NewID: newID, Clock: clock.NewFake(time.Unix(100, 0))}
}

func createScript(t *testing.T, s *cache.Store) string {
	t.Helper()
	id := s.NewID()
	now := s.Clock.Now().UnixMilli()
	_, err := s.DB.Write.ExecContext(t.Context(), `INSERT INTO scripts
		(id, name, code, interval_min, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, "script", "", 5, now, now)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func deleteScript(t *testing.T, s *cache.Store, id string) {
	t.Helper()
	if _, err := s.DB.Write.ExecContext(t.Context(), `DELETE FROM scripts WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
}

func assertInsert(t *testing.T, s *cache.Store, scriptID, runID, key, data string, want bool) {
	t.Helper()
	got, err := s.Insert(t.Context(), scriptID, runID, key, []byte(data))
	if err != nil || got != want {
		t.Fatalf("Insert(%q) = (%t, %v), want (%t, nil)", key, got, err, want)
	}
}

func assertLookup(t *testing.T, s *cache.Store, scriptID, key, wantData string, wantFound bool) {
	t.Helper()
	data, found, err := s.Lookup(t.Context(), scriptID, key)
	if err != nil || string(data) != wantData || found != wantFound {
		t.Fatalf("Lookup(%q) = (%q, %t, %v), want (%q, %t, nil)", key, data, found, err, wantData, wantFound)
	}
}

func sweep(t *testing.T, s *cache.Store, scriptID, runID string, touched []string) {
	t.Helper()
	ctx := t.Context()
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		return cache.MarkAndSweep(ctx, tx, scriptID, runID, touched)
	})
	if err != nil {
		t.Fatal(err)
	}
}
