// Package ids generates row ids.
package ids

import (
	"fmt"
	"sync/atomic"

	"github.com/google/uuid"
)

// NewID returns a new UUID v7 string.
type NewID func() string

// UUIDv7 is the production NewID.
func UUIDv7() string {
	return uuid.Must(uuid.NewV7()).String()
}

// Sequence returns a deterministic, increasing, goroutine-safe NewID for
// tests. Its ids sort in creation order like UUID v7.
func Sequence() NewID {
	var n atomic.Int64

	return func() string {
		return fmt.Sprintf("00000000-0000-7000-8000-%012d", n.Add(1))
	}
}
