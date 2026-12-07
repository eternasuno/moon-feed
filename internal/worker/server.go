package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/upstream"
	"github.com/eternasuno/moon-feed/internal/webfetch"
)

// ReadStart reads the Start frame that begins a run.
func ReadStart(r io.Reader) (Start, error) {
	f, err := readFrame(r, startFrameLimit)
	if err != nil {
		return Start{}, err
	}

	if f.Kind != kindStart {
		return Start{}, fmt.Errorf("expected worker start frame, got kind %d", f.Kind)
	}

	return f.Start, nil
}

// Execute runs start.Code and writes the Done frame. It sets no process-wide state.
func Execute(ctx context.Context, deps ServeDeps, start Start, r io.Reader, w io.Writer) error {
	if start.HasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, time.UnixMilli(start.DeadlineUnixMilli))
		defer cancel()
	}

	feeds, pages := deps.Fetchers(start)
	conn := childConn{r: r, w: w, limit: frameLimit(start.Limits)}
	host := &childHost{
		conn:        conn,
		clock:       deps.Clock,
		feedFetcher: feeds,
		pageFetcher: pages,
		feeds:       start.Feeds,
		memory:      start.Limits.Memory,
	}
	res := sandbox.Run(ctx, start.Code, host, start.Limits)

	return conn.write(&frame{Kind: kindDone, Done: encodeResult(res)})
}

func encodeResult(res sandbox.Result) done {
	if res.Err != nil {
		return done{Failed: true, Err: res.Err.Error()}
	}

	value, err := luavalue.Encode(res.Value)
	if err != nil {
		return done{Failed: true, Err: fmt.Sprintf("internal script engine error: encode result: %v", err)}
	}

	return done{Value: value}
}

// Serve is ReadStart followed by Execute.
func Serve(ctx context.Context, deps ServeDeps, r io.Reader, w io.Writer) error {
	start, err := ReadStart(r)
	if err != nil {
		return err
	}

	return Execute(ctx, deps, start, r, w)
}

// HTTPFetchers returns ServeDeps.Fetchers backed by upstream and webfetch. direct builds the
// egress-guarded client for feeds and direct requests; browserless is the plain Browserless client.
// Settings are fixed at run start.
func HTTPFetchers(direct func(allowPrivate bool) *http.Client, browserless *http.Client) func(Start) (FeedFetcher, PageFetcher) {
	return func(start Start) (FeedFetcher, PageFetcher) {
		client := direct(start.AllowPrivate)
		snapshot := settingsSnapshot{value: start.Settings}
		feeds := &upstream.Fetcher{Client: client, Settings: snapshot}
		pages := &webfetch.Client{Direct: client, Browserless: browserless, Settings: snapshot, AllowPrivate: start.AllowPrivate}

		return feeds, pages
	}
}

type settingsSnapshot struct {
	value settings.Settings
}

func (s settingsSnapshot) Get() settings.Settings {
	return s.value
}
