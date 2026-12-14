package cache_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/cache"
)

func TestListPagination(t *testing.T) {
	s := openCache(t)
	script := createScript(t, s)
	for _, key := range []string{"c", "a", "b"} {
		assertInsert(t, s, script, "run", key, "1", 10, true)
	}

	first, err := s.List(t.Context(), script, cache.ListQuery{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}

	if len(first.Entries) != 2 || first.Entries[0].Key != "a" || first.Entries[1].Key != "b" ||
		first.NextAfter == nil || *first.NextAfter != "b" {
		t.Fatalf("first page = %+v, want a, b with cursor b", first)
	}

	last, err := s.List(t.Context(), script, cache.ListQuery{After: *first.NextAfter, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}

	if len(last.Entries) != 1 || last.Entries[0].Key != "c" || last.NextAfter != nil {
		t.Fatalf("last page = %+v, want c without cursor", last)
	}
}

func TestListLiteralPrefixAndScriptTotals(t *testing.T) {
	s := openCache(t)
	script := createScript(t, s)
	assertInsert(t, s, script, "run", "%_match", "12", 10, true)
	assertInsert(t, s, script, "run", "x_match", "1", 10, true)
	assertInsert(t, s, script, "run", "%xmatch", "123", 10, true)
	assertInsert(t, s, createScript(t, s), "run", "%_other", "1", 10, true)
	page, err := s.List(t.Context(), script, cache.ListQuery{Prefix: "%_", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}

	if page.TotalCount != 3 || page.TotalBytes != 6 || page.NextAfter != nil ||
		len(page.Entries) != 1 || page.Entries[0].Key != "%_match" {
		t.Fatalf("filtered page = %+v, want only %%_match and totals of 3 entries, 6 bytes", page)
	}
}

func TestListEmptyScript(t *testing.T) {
	s := openCache(t)
	page, err := s.List(t.Context(), createScript(t, s), cache.ListQuery{Limit: cache.MaxPageSize})
	if err != nil {
		t.Fatal(err)
	}

	if page.Entries == nil || len(page.Entries) != 0 || page.NextAfter != nil || page.TotalCount != 0 || page.TotalBytes != 0 {
		t.Fatalf("expected empty page with non-nil entries, got %#v", page)
	}
}

func TestAdminUnknownScript(t *testing.T) {
	s := openCache(t)
	if _, err := s.List(t.Context(), "missing", cache.ListQuery{Limit: 1}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("List error = %v, want ErrNotFound", err)
	}

	if _, err := s.DeleteEntries(t.Context(), "missing", []string{"id"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("DeleteEntries error = %v, want ErrNotFound", err)
	}
}

func TestAdminValidation(t *testing.T) {
	s := openCache(t)
	script := createScript(t, s)
	for _, limit := range []int{0, 201} {
		_, err := s.List(t.Context(), script, cache.ListQuery{Limit: limit})
		var validation *apperr.Error
		if !errors.As(err, &validation) || *validation != *apperr.Validation("limit", "must be between 1 and 200") {
			t.Errorf("List limit %d error = %v, want limit validation", limit, err)
		}
	}

	_, err := s.DeleteEntries(t.Context(), script, nil)
	var validation *apperr.Error
	if !errors.As(err, &validation) || *validation != *apperr.Validation("entry_ids", "must list at least one entry") {
		t.Errorf("DeleteEntries without IDs error = %v, want entry_ids validation", err)
	}

	if deleted, err := s.DeleteEntries(t.Context(), script, make([]string, 2000)); err != nil || deleted != 0 {
		t.Errorf("DeleteEntries 2000 unknown IDs = %d, %v; want 0, nil", deleted, err)
	}
}

func TestGetDisplayValue(t *testing.T) {
	s := openCache(t)
	script := createScript(t, s)
	entry := insertAdminEntry(t, s, script, `{"n":9007199254740993}`)
	got, err := s.Get(t.Context(), script, entry.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Entry != entry || got.Truncated || got.Value != "{\n  \"n\": 9007199254740993\n}" {
		t.Fatalf("unexpected display value %+v", got)
	}

	if _, err := s.Get(t.Context(), createScript(t, s), entry.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get foreign entry error = %v, want ErrNotFound", err)
	}
}

func TestGetTruncatedValue(t *testing.T) {
	s := openCache(t)
	script := createScript(t, s)
	const start = `{"text":"`
	prefix := start + strings.Repeat("a", cache.MaxDisplayBytes-len(start)-3)
	entry := insertAdminEntry(t, s, script, prefix+`🌙"}`)
	got, err := s.Get(t.Context(), script, entry.ID)
	if err != nil {
		t.Fatal(err)
	}

	if !got.Truncated || !utf8.ValidString(got.Value) || got.Value != prefix {
		t.Fatalf("got truncated=%t, %d bytes, want valid raw prefix of %d bytes", got.Truncated, len(got.Value), len(prefix))
	}
}

func TestDeleteEntriesScopedCount(t *testing.T) {
	s := openCache(t)
	script, other := createScript(t, s), createScript(t, s)
	own := insertAdminEntry(t, s, script, "1")
	foreign := insertAdminEntry(t, s, other, "2")
	assertInsert(t, s, script, "run", "keep", "3", 10, true)
	count, err := s.DeleteEntries(t.Context(), script, []string{own.ID, foreign.ID, own.ID, "missing"})
	if err != nil || count != 1 {
		t.Fatalf("DeleteEntries = (%d, %v), want (1, nil)", count, err)
	}

	assertLookup(t, s, script, own.Key, "", false)
	assertLookup(t, s, script, "keep", "3", true)
	assertLookup(t, s, other, foreign.Key, "2", true)
}

func insertAdminEntry(t *testing.T, s *cache.Store, script, data string) cache.Entry {
	t.Helper()
	assertInsert(t, s, script, "run", "key", data, int64(len(data)), true)
	page, err := s.List(t.Context(), script, cache.ListQuery{Limit: 1})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("List after insert = (%+v, %v), want one entry", page, err)
	}

	return page.Entries[0]
}
