// Package worker runs one script in a child process of the moonfeed binary. The child runs the
// Lua sandbox with feed, web and clock access; the parent keeps the cache, LLM calls and logs.
// The child is trusted code: only the script it runs is untrusted.
package worker

import (
	"context"
	"io"
	"strconv"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// ExitMemory is the child exit status when the memory watchdog stops a run. It differs from the
// status of a killed process (1 on Windows) and of an unrecovered Go panic (2).
const ExitMemory = 86

// Start is the first message of a run. Settings must not carry the LLM API key.
type Start struct {
	Code   string
	Limits sandbox.Limits
	// DeadlineUnixMilli is the wall-clock run deadline; it applies only when HasDeadline is set.
	HasDeadline       bool
	DeadlineUnixMilli int64
	Feeds             []model.Feed
	Settings          settings.Settings
	AllowPrivate      bool
	SelfURL           string
	WantFeed          bool
}

// Result is the outcome of a run. On success XML, ItemCount and BuiltUnixMilli are set.
// Feed is set only when Start.WantFeed is true.
type Result struct {
	Feed           *rss.Channel
	XML            []byte
	ItemCount      int
	BuiltUnixMilli int64
	Err            error
}

// ParentHost is the part of sandbox.Host that stays in the parent process.
type ParentHost interface {
	CacheGet(ctx context.Context, key string) ([]byte, bool, error)
	CachePut(ctx context.Context, key string, data []byte) (bool, error)
	LLM(ctx context.Context, req model.LLMRequest) (string, error)
	Decide(ctx context.Context, req model.DecisionRequest) ([]byte, error)
	Log(line string)
}

// FeedFetcher reads one configured upstream feed.
type FeedFetcher interface {
	Fetch(ctx context.Context, feed model.Feed) (model.FeedData, error)
}

// PageFetcher performs one ctx.http.fetch or ctx.http.unblock request.
type PageFetcher interface {
	Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error)
	Unblock(ctx context.Context, req model.UnblockRequest) (string, error)
}

// ServeDeps are the child-side dependencies of a run.
type ServeDeps struct {
	Clock clock.Clock
	// Fetchers builds the feed and page fetchers for a run from its Start.
	Fetchers func(start Start) (FeedFetcher, PageFetcher)
}

// Process is a started worker. Kill must also unblock pending reads and writes on both pipes.
type Process interface {
	Stdin() io.Writer
	Stdout() io.Reader
	// Kill requests worker termination.
	Kill()
	// Wait waits for the worker to exit exactly once and returns its exit status and any error
	// other than a non-zero status.
	Wait() (exitCode int, err error)
	// Diagnostics returns the retained tail of the worker's stderr; valid after Wait.
	Diagnostics() string
}

// Spawner starts workers.
type Spawner interface {
	Spawn() (Process, error)
}

// EngineError reports a worker failure that is not a script outcome. Its message is fixed;
// Diagnostics may contain unredacted worker output and must be redacted before logging.
type EngineError struct {
	Exit        int
	Cause       error
	Diagnostics string
}

func (e *EngineError) Error() string {
	if e.Cause != nil {
		return "internal script engine error: worker failed: " + e.Cause.Error()
	}

	return "internal script engine error: worker failed (exit " + strconv.Itoa(e.Exit) + ")"
}

func (e *EngineError) Unwrap() error { return e.Cause }

// OutputError reports a validation or rendering failure, including oversized RSS.
type OutputError struct {
	Message string
}

func (e *OutputError) Error() string { return e.Message }

type frameKind uint8

const (
	kindStart frameKind = iota + 1
	kindCall
	kindReply
	kindLog
	kindDone
)

type method uint8

const (
	methodCacheGet method = iota + 1
	methodCachePut
	methodLLM
	methodDecide
)

// frame is the single wire message. Only the field matching Kind is meaningful; fields are values,
// not pointers, because gob drops pointers to zero values.
type frame struct {
	Kind  frameKind
	Start Start
	Call  call
	Reply reply
	Log   string
	Done  done
}

type call struct {
	Method method
	Key    string
	Data   []byte
	LLM    model.LLMRequest
	Decide model.DecisionRequest
}

type reply struct {
	Data   []byte
	Found  bool
	Stored bool
	Text   string
	Failed bool
	Err    string
}

// A Done frame is followed by exactly XMLBytes raw XML bytes. Failed runs have no trailer.
type done struct {
	XMLBytes       uint64
	ItemCount      int
	BuiltUnixMilli int64
	Feed           rss.Channel
	Failed         bool
	Output         bool
	Err            string
}
