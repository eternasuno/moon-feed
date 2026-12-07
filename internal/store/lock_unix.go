//go:build unix

package store

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func lockDirectory(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- Path is a fixed filename under the configured data directory.
	if err != nil {
		return nil, fmt.Errorf("open store lock file: %w", err)
	}

	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		closeErr := lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.Join(fmt.Errorf("another instance holds the store lock: %w", err), closeErr)
		}

		return nil, errors.Join(fmt.Errorf("lock store directory: %w", err), closeErr)
	}

	return lock, nil
}
