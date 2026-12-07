//go:build windows

package store

import "testing"

func TestDatabaseURIWindows(t *testing.T) {
	path := `C:\x y\moonfeed.db`
	if got, want := databaseURI(path), "file:///C:/x%20y/moonfeed.db?"+sqlitePragmas; got != want {
		t.Errorf("databaseURI(%q) = %q, want %q", path, got, want)
	}
}
