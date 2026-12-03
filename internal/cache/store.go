// Package cache stores per-script JSON values and sweeps unused entries.
package cache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/store"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Store persists cache entries with the current per-script capacity limits.
type Store struct {
	DB    *store.DB
	NewID ids.NewID
	Clock clock.Clock
}

// Lookup returns the stored JSON and whether the key exists.
func (s *Store) Lookup(ctx context.Context, scriptID, key string) ([]byte, bool, error) {
	var data []byte
	err := s.DB.Read.QueryRowContext(ctx, `SELECT value FROM cache_entries WHERE script_id = ? AND key = ?`,
		scriptID, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("lookup cache entry: %w", err)
	}

	return data, true, nil
}

// ErrEntryTooLarge reports a cache hit whose value exceeds the lookup budget.
var ErrEntryTooLarge = errors.New("cache entry exceeds lookup budget")

// LookupWithinLimit reads a cache hit only if its stored size fits maxBytes.
func (s *Store) LookupWithinLimit(ctx context.Context, scriptID, key string, maxBytes uint64) ([]byte, bool, error) {
	var data []byte
	err := s.DB.Read.QueryRowContext(ctx, `SELECT CASE WHEN size_bytes <= ? THEN value END
		FROM cache_entries WHERE script_id = ? AND key = ?`, min(maxBytes, math.MaxInt64), scriptID, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("lookup cache entry: %w", err)
	}

	if data == nil {
		return nil, false, ErrEntryTooLarge
	}

	return data, true, nil
}

// Insert stores a value if the script still exists and the value fits its cache.
func (s *Store) Insert(ctx context.Context, scriptID, runID, key string, data []byte, maxTotalBytes int64) (bool, error) {
	var stored bool
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var totalBytes int64
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0)
			FROM cache_entries WHERE script_id = ? AND key <> ?`, scriptID, key).Scan(&totalBytes)
		if err != nil {
			return fmt.Errorf("check cache capacity: %w", err)
		}

		if totalBytes+int64(len(data)) > maxTotalBytes {
			return nil
		}

		result, err := tx.ExecContext(ctx, `INSERT INTO cache_entries (id, script_id, key, value, size_bytes, last_run_id, created_at)
			SELECT ?, id, ?, ?, ?, ?, ? FROM scripts WHERE id = ?
			ON CONFLICT (script_id, key) DO UPDATE SET
				value = excluded.value, size_bytes = excluded.size_bytes, last_run_id = excluded.last_run_id`,
			s.NewID(), key, string(data), len(data), runID, s.Clock.Now().UnixMilli(), scriptID)
		if err != nil {
			return err
		}

		rows, err := result.RowsAffected()
		stored = rows != 0

		return err
	})
	if IsSQLiteTooBig(err) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("insert cache entry: %w", err)
	}

	return stored, nil
}

// IsSQLiteTooBig reports that a SQLite value or row exceeds the engine's limit.
func IsSQLiteTooBig(err error) bool {
	var sqliteErr *sqlite.Error

	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_TOOBIG
}

// MarkAndSweep keeps touched entries and this run's inserts in the publishing transaction.
func MarkAndSweep(ctx context.Context, tx *sql.Tx, scriptID, runID string, touched []string) error {
	const chunkSize = 500
	for keys := range slices.Chunk(touched, chunkSize) {
		args := make([]any, 0, 2+len(keys))
		args = append(args, runID, scriptID)
		for _, key := range keys {
			args = append(args, key)
		}

		placeholders := "?" + strings.Repeat(", ?", len(keys)-1)
		// #nosec G202 -- The generated fragment contains only placeholders and separators.
		_, err := tx.ExecContext(ctx, `UPDATE cache_entries SET last_run_id = ?
			WHERE script_id = ? AND key IN (`+placeholders+`)`, args...)
		if err != nil {
			return fmt.Errorf("mark cache entries: %w", err)
		}
	}

	_, err := tx.ExecContext(ctx, `DELETE FROM cache_entries WHERE script_id = ? AND last_run_id <> ?`, scriptID, runID)
	if err != nil {
		return fmt.Errorf("sweep cache entries: %w", err)
	}

	return nil
}
