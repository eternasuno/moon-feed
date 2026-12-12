package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/store"
)

// Service persists the global settings and publishes an immutable snapshot.
type Service struct {
	db *store.DB

	// Keep commit and publication in the same order across concurrent saves.
	saveMu   sync.Mutex
	snapshot atomic.Pointer[Settings]
}

// Load reads stored settings and inserts defaults for missing keys.
func Load(ctx context.Context, db *store.DB, newID ids.NewID, version string) (*Service, error) {
	v := Defaults(version)
	defaults, err := encodeSettings(v)
	if err != nil {
		return nil, fmt.Errorf("encode default settings: %w", err)
	}

	err = db.WriteTx(ctx, func(tx *sql.Tx) error {
		return loadSettings(ctx, tx, newID, defaults, &v)
	})
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}

	s := &Service{db: db}
	s.snapshot.Store(&v)

	return s, nil
}

func loadSettings(ctx context.Context, tx *sql.Tx, newID ids.NewID, defaults map[string]json.RawMessage, v *Settings) error {
	stored, err := readSettings(ctx, tx)
	if err != nil {
		return err
	}

	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		if value, found := stored[key]; found {
			defaults[key] = value

			continue
		}

		_, err := tx.ExecContext(ctx, `INSERT INTO settings (id, key, value) VALUES (?, ?, ?)`,
			newID(), key, string(defaults[key]))
		if err != nil {
			return err
		}
	}

	encoded, err := json.Marshal(defaults)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(encoded, v); err != nil {
		return err
	}

	return v.Validate()
}

func readSettings(ctx context.Context, tx *sql.Tx) (map[string]json.RawMessage, error) {
	rows, err := tx.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}

	defer func() { _ = rows.Close() }()
	values := make(map[string]json.RawMessage)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}

		values[key] = json.RawMessage(value)
	}

	return values, rows.Err()
}

func encodeSettings(v Settings) (map[string]json.RawMessage, error) {
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	var values map[string]json.RawMessage
	err = json.Unmarshal(encoded, &values)

	return values, err
}

// Get returns a copy of the current settings.
func (s *Service) Get() Settings {
	return *s.snapshot.Load()
}

// Save validates and persists settings before publishing them to readers.
func (s *Service) Save(ctx context.Context, v Settings) error {
	_, err := s.Update(ctx, func(Settings) Settings { return v })

	return err
}

// Update derives new settings from the current ones while holding the save lock,
// then validates, persists and publishes them.
func (s *Service) Update(ctx context.Context, apply func(current Settings) Settings) (Settings, error) {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	v := apply(s.Get())
	if err := v.Validate(); err != nil {
		return Settings{}, err
	}

	if err := v.validateLLMComplete(); err != nil {
		return Settings{}, err
	}

	values, err := encodeSettings(v)
	if err != nil {
		return Settings{}, fmt.Errorf("encode settings: %w", err)
	}

	// Keep every key update in the same transaction as the save.
	err = s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		for _, key := range slices.Sorted(maps.Keys(values)) {
			var id string
			err := tx.QueryRowContext(ctx, `UPDATE settings SET value = ? WHERE key = ? RETURNING id`,
				string(values[key]), key).Scan(&id)
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return Settings{}, fmt.Errorf("save settings: %w", err)
	}

	s.snapshot.Store(&v)

	return v, nil
}
