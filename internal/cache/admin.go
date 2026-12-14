package cache

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

// Entry is the metadata of one stored cache value.
type Entry struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt int64  `json:"created_at"`
}

// Page is one key-ordered page of a script's cache entries with the script's totals.
type Page struct {
	TotalCount int64   `json:"total_count"`
	TotalBytes int64   `json:"total_bytes"`
	Entries    []Entry `json:"entries"`
	NextAfter  *string `json:"next_after"`
}

// EntryValue is one entry with its value prepared for display.
type EntryValue struct {
	Entry

	Value     string `json:"value"`
	Truncated bool   `json:"truncated"`
}

// ListQuery selects a page of entries.
type ListQuery struct {
	Prefix string
	After  string
	Limit  int
}

const (
	// DefaultPageSize is the page size when the request omits a limit.
	DefaultPageSize = 100
	// MaxPageSize is the largest accepted page size.
	MaxPageSize = 200
	// MaxDisplayBytes is the largest value returned in full; longer values are truncated.
	MaxDisplayBytes = 1 << 20
)

// List returns a page of the script's entries.
func (s *Store) List(ctx context.Context, scriptID string, query ListQuery) (Page, error) {
	if query.Limit < 1 || query.Limit > MaxPageSize {
		return Page{}, apperr.Validation("limit", fmt.Sprintf("must be between 1 and %d", MaxPageSize))
	}

	var page Page
	err := s.DB.ReadTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT COUNT(c.id), COALESCE(SUM(c.size_bytes), 0)
			FROM scripts s LEFT JOIN cache_entries c ON c.script_id = s.id
			WHERE s.id = ? GROUP BY s.id`, scriptID).Scan(&page.TotalCount, &page.TotalBytes)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("read cache totals: %w", err)
		}

		page.Entries, err = listEntries(ctx, tx, scriptID, query)

		return err
	})
	if err != nil {
		return Page{}, err
	}

	if len(page.Entries) > query.Limit {
		page.Entries = page.Entries[:query.Limit]
		page.NextAfter = &page.Entries[query.Limit-1].Key
	}

	return page, nil
}

func listEntries(ctx context.Context, tx *sql.Tx, scriptID string, query ListQuery) ([]Entry, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, key, size_bytes, created_at FROM cache_entries
		WHERE script_id = ? AND substr(key, 1, length(?)) = ? AND key > ? ORDER BY key LIMIT ?`,
		scriptID, query.Prefix, query.Prefix, query.After, query.Limit+1)
	if err != nil {
		return nil, fmt.Errorf("list cache entries: %w", err)
	}

	defer func() { _ = rows.Close() }()
	entries := make([]Entry, 0, query.Limit+1)
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.ID, &entry.Key, &entry.SizeBytes, &entry.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan cache entry: %w", err)
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cache entries: %w", err)
	}

	return entries, nil
}

// Get returns one entry of the script with its display value.
func (s *Store) Get(ctx context.Context, scriptID, entryID string) (EntryValue, error) {
	var entry EntryValue
	var data []byte
	err := s.DB.Read.QueryRowContext(ctx, `SELECT id, key, size_bytes, created_at,
		CASE WHEN size_bytes <= ? THEN value ELSE substr(CAST(value AS BLOB), 1, ?) END
		FROM cache_entries WHERE script_id = ? AND id = ?`, MaxDisplayBytes, MaxDisplayBytes, scriptID, entryID).
		Scan(&entry.ID, &entry.Key, &entry.SizeBytes, &entry.CreatedAt, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return EntryValue{}, apperr.ErrNotFound
	}

	if err != nil {
		return EntryValue{}, fmt.Errorf("read cache entry: %w", err)
	}

	if entry.SizeBytes > MaxDisplayBytes {
		entry.Truncated = true
		start := len(data) - 1
		for start > 0 && !utf8.RuneStart(data[start]) {
			start--
		}

		if start >= 0 && !utf8.FullRune(data[start:]) {
			data = data[:start]
		}

		entry.Value = string(data)

		return entry, nil
	}

	var formatted bytes.Buffer
	if err := json.Indent(&formatted, data, "", "  "); err != nil {
		return EntryValue{}, fmt.Errorf("indent cache value: %w", err)
	}

	entry.Value = formatted.String()

	return entry, nil
}

// DeleteEntries deletes the listed entries of the script and returns how many were deleted.
func (s *Store) DeleteEntries(ctx context.Context, scriptID string, entryIDs []string) (int64, error) {
	if len(entryIDs) == 0 {
		return 0, apperr.Validation("entry_ids", "must list at least one entry")
	}

	var deleted int64
	err := s.DB.WriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM scripts WHERE id = ?`, scriptID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.ErrNotFound
		}

		if err != nil {
			return fmt.Errorf("check cache script: %w", err)
		}

		deleted, err = deleteEntries(ctx, tx, scriptID, entryIDs)

		return err
	})
	if err != nil {
		return 0, err
	}

	return deleted, nil
}

func deleteEntries(ctx context.Context, tx *sql.Tx, scriptID string, entryIDs []string) (int64, error) {
	args := make([]any, 1+len(entryIDs))
	args[0] = scriptID
	for i, id := range entryIDs {
		args[i+1] = id
	}

	placeholders := "?" + strings.Repeat(", ?", len(entryIDs)-1)
	// #nosec G202 -- The generated fragment contains only placeholders and separators.
	result, err := tx.ExecContext(ctx, `DELETE FROM cache_entries WHERE script_id = ? AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("delete cache entries: %w", err)
	}

	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count deleted cache entries: %w", err)
	}

	return deleted, nil
}
