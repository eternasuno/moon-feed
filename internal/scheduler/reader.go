// Package scheduler fetches due feeds and applies the results.
package scheduler

import (
	"context"

	"github.com/eternasuno/moon-feed/internal/source"
)

// SourceReader reads a feed source; *source.Reader implements it.
type SourceReader interface {
	Read(ctx context.Context, src source.Source) (source.Result, error)
}
