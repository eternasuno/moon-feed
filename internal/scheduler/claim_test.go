package scheduler

import (
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

func TestClaimResolvesPersistedScriptLimits(t *testing.T) {
	ctx := t.Context()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	newID := ids.Sequence()
	prefs, err := settings.Load(ctx, db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	cfg := prefs.Get()
	cfg.DefaultTimeoutSec, cfg.DefaultMemoryMiB, cfg.DefaultCacheMiB = 240, 96, 48
	if err := prefs.Save(ctx, cfg); err != nil {
		t.Fatal(err)
	}

	fake := clock.NewFake(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	s := &Scheduler{DB: db, Clock: fake, Runner: &runner.Runner{Settings: prefs, NewID: newID}}
	for _, tc := range []struct {
		name                   string
		timeout, memory, cache *int
		want                   runner.Limits
	}{
		{"overrides", new(30), new(32), new(7), runner.Limits{Timeout: 30 * time.Second, MemoryBytes: 32 << 20, CacheBytes: 7 << 20}},
		{"NULL defaults", nil, nil, nil, runner.Limits{Timeout: 240 * time.Second, MemoryBytes: 96 << 20, CacheBytes: 48 << 20}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, now := newID(), fake.Now().UnixMilli()
			if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO scripts
				(id, name, code, status, timeout_sec, memory_mib, cache_mib, created_at, updated_at)
				VALUES (?, ?, '', 'active', ?, ?, ?, ?, ?)`, id, tc.name, tc.timeout, tc.memory, tc.cache, now, now); err != nil {
				t.Fatal(err)
			}

			if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO jobs (id, script_id, state, next_run_at)
				VALUES (?, ?, 'idle', ?)`, newID(), id, now); err != nil {
				t.Fatal(err)
			}

			claim, err := s.claim(t.Context(), id)
			if err != nil || claim == nil {
				t.Fatalf("claim = %+v, error = %v", claim, err)
			}

			if claim.Limits != tc.want {
				t.Fatalf("claim limits = %+v, want %+v", claim.Limits, tc.want)
			}
		})
	}
}
