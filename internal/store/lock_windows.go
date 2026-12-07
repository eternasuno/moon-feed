//go:build windows

package store

import (
	"fmt"
	"os"
)

// lockDirectory opens the lock file without excluding other instances. Windows is development-only.
func lockDirectory(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- Path is a fixed filename under the configured data directory.
	if err != nil {
		return nil, fmt.Errorf("open store lock file: %w", err)
	}

	return lock, nil
}
