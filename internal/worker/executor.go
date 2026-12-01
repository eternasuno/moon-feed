// Package worker claims jobs, runs them in the sandbox and commits results.
package worker

import (
	"context"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

// Executor runs one script request; sandbox.Runner implements it.
type Executor interface {
	Run(ctx context.Context, req sandbox.Request) sandbox.Result
}
