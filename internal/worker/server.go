package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/upstream"
	"github.com/eternasuno/moon-feed/internal/webfetch"
)

// readStart reads the Start frame that begins a run.
func readStart(r io.Reader) (Start, error) {
	f, err := readFrame(r, startFrameLimit)
	if err != nil {
		return Start{}, err
	}

	if f.Kind != kindStart {
		return Start{}, fmt.Errorf("expected worker start frame, got kind %d", f.Kind)
	}

	return f.Start, nil
}

// execute runs start.Code and writes the Done frame and XML trailer. It sets no process-wide state.
func execute(ctx context.Context, deps ServeDeps, start Start, r io.Reader, w io.Writer) error {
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
		PageFetcher: pages,
		feeds:       start.Feeds,
		memory:      start.Limits.Memory,
	}
	res := sandbox.Run(ctx, start.Code, host, start.Limits)

	result, xml := renderResult(res, deps.Clock, start)

	return writeDone(conn, result, xml, trailerLimit(start.Limits))
}

func renderResult(res sandbox.Result, clock clock.Clock, start Start) (done, []byte) {
	if res.Err != nil {
		return done{Failed: true, Err: res.Err.Error()}, nil
	}

	feed, err := rss.Validate(res.Value)
	if err != nil {
		return done{Failed: true, Output: true, Err: err.Error()}, nil
	}

	built := clock.Now()
	xml, err := rss.Render(feed, start.SelfURL, built)
	if err != nil {
		return done{Failed: true, Output: true, Err: err.Error()}, nil
	}

	result := done{ItemCount: len(feed.Items), BuiltUnixMilli: built.UnixMilli(), HasFeed: start.WantFeed}
	if start.WantFeed {
		result.Feed = feed
	}

	return result, xml
}

func writeDone(conn childConn, result done, xml []byte, limit uint64) error {
	result.XMLBytes = uint64(len(xml))
	if result.XMLBytes > limit {
		result = done{Failed: true, Output: true, Err: "rendered RSS is too large to store"}
		xml = nil
	}

	if err := conn.write(&frame{Kind: kindDone, Done: result}); err != nil {
		return err
	}

	if len(xml) > 0 {
		if _, err := conn.w.Write(xml); err != nil {
			return fmt.Errorf("write worker XML trailer: %w", err)
		}
	}

	return nil
}

// Serve reads a Start frame, runs the script, and writes the result.
func Serve(ctx context.Context, deps ServeDeps, r io.Reader, w io.Writer) error {
	start, err := readStart(r)
	if err != nil {
		return err
	}

	return execute(ctx, deps, start, r, w)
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
