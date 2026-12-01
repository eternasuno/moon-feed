package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/store"
)

// Service persists the global settings and publishes an immutable snapshot.
type Service struct {
	db    *store.DB
	clock clock.Clock
	rowID string

	// Keep commit and publication in the same order across concurrent saves.
	saveMu   sync.Mutex
	snapshot atomic.Pointer[Settings]
}

// Load reads the stored settings, inserting defaults on the first startup.
func Load(ctx context.Context, db *store.DB, c clock.Clock, newID ids.NewID, version string) (*Service, error) {
	s := &Service{db: db, clock: c}
	v := Defaults(version)
	err := db.WriteTx(ctx, func(tx *sql.Tx) error {
		var stored string
		err := tx.QueryRowContext(ctx, `SELECT id, value_json FROM settings`).Scan(&s.rowID, &stored)
		if errors.Is(err, sql.ErrNoRows) {
			s.rowID = newID()

			return insertDefaults(ctx, tx, s.rowID, v, c.Now().UnixMilli())
		}

		if err != nil {
			return err
		}

		return json.Unmarshal([]byte(stored), &v)
	})
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}

	s.snapshot.Store(&v)

	return s, nil
}

func insertDefaults(ctx context.Context, tx *sql.Tx, id string, v Settings, updatedAt int64) error {
	encoded, err := json.Marshal(v)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO settings (id, value_json, updated_at) VALUES (?, ?, ?)`,
		id, string(encoded), updatedAt)

	return err
}

// Get returns a copy of the current settings.
func (s *Service) Get() Settings {
	return *s.snapshot.Load()
}

// Save validates and persists settings before publishing them to readers.
func (s *Service) Save(ctx context.Context, v Settings) error {
	if err := v.Validate(); err != nil {
		return err
	}

	encoded, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	// The transaction makes a canceled Scan roll back instead of committing
	// a row the snapshot below never publishes.
	err = s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		var id string

		return tx.QueryRowContext(ctx, `UPDATE settings SET value_json = ?, updated_at = ? WHERE id = ? RETURNING id`,
			string(encoded), s.clock.Now().UnixMilli(), s.rowID).Scan(&id)
	})
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}

	s.snapshot.Store(&v)

	return nil
}
