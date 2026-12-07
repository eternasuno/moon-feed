//go:build native

package store

import (
	"path/filepath"
	"testing"
)

func TestNativeOpenReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with space")
	db, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	db, err = Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close reopened store: %v", err)
	}
}
