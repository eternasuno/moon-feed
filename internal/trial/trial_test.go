package trial_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/trial"
)

type readerFunc func(context.Context, source.Source) (source.Result, error)

func (f readerFunc) Read(ctx context.Context, src source.Source) (source.Result, error) {
	return f(ctx, src)
}

type executorFunc func(context.Context, sandbox.Request) sandbox.Result

func (f executorFunc) Run(ctx context.Context, req sandbox.Request) sandbox.Result {
	return f(ctx, req)
}

func TestSamples(t *testing.T) {
	svc, f := newService(t)
	entries := []source.Entry{
		{Item: item.Item{Title: "third alphabetically"}, GUID: "duplicate"},
		{Item: item.Item{Title: "first alphabetically"}, GUID: "duplicate"},
		{Item: item.Item{Title: "second alphabetically"}},
		{Item: item.Item{Title: "excluded"}},
	}
	before := readDatabaseState(t, svc.Repo.DB, f.ID)
	svc.Repo.Clock.(*clock.Fake).Advance(time.Hour)
	for _, count := range []int{4, 2, 0} {
		svc.Reader = readerFunc(func(_ context.Context, src source.Source) (source.Result, error) {
			if src != f.Source {
				t.Fatalf("read source = %+v, want %+v", src, f.Source)
			}

			return source.Result{Entries: entries[:count]}, nil
		})
		want := make([]item.Item, 0, min(count, 3))
		for _, entry := range entries[:min(count, 3)] {
			want = append(want, entry.Item)
		}

		got, err := svc.Samples(t.Context(), f.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("samples with %d entries = %+v, %v, want %+v", count, got, err, want)
		}
	}

	if got := readDatabaseState(t, svc.Repo.DB, f.ID); got != before {
		t.Fatalf("database after sampling = %+v, want %+v", got, before)
	}
}

func TestSamplesReadFailure(t *testing.T) {
	svc, f := newService(t)
	want := apperr.Upstream("source unavailable")
	svc.Reader = readerFunc(func(context.Context, source.Source) (source.Result, error) {
		return source.Result{}, want
	})
	if _, err := svc.Samples(t.Context(), f.ID); err != want { //nolint:errorlint // The reader error must pass through without wrapping.
		t.Fatalf("sample error = %v, want original error %v", err, want)
	}
}

func TestUnknownFeed(t *testing.T) {
	svc, _ := newService(t)
	if _, err := svc.Samples(t.Context(), "missing"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("sample error = %v, want not found", err)
	}

	if _, err := svc.Run(t.Context(), "missing", "", item.Item{}); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("run error = %v, want not found", err)
	}
}

func TestRunProcessed(t *testing.T) {
	svc, f := newService(t)
	before := readDatabaseState(t, svc.Repo.DB, f.ID)
	code := `function process(item, ctx)
  ctx.log(ctx.feed.name, ctx.feed.url, ctx.feed.title, ctx.feed.link)
  item.content = '<p>Edited</p><script>bad()</script>'
  return item
end`
	got, err := svc.Run(t.Context(), f.ID, code, item.Item{Title: "Original"})
	want := item.Item{Title: "Original", Content: "<p>Edited</p>", Categories: []string{}}
	if err != nil || got.Status != item.StatusProcessed || got.Error != nil || !reflect.DeepEqual(got.Output, &want) {
		t.Fatalf("processed outcome = %+v, output = %+v, error = %v, want %+v", got, got.Output, err, want)
	}

	wantLogs := []string{strings.Join([]string{f.Name, f.Source.Value, f.Channel.Title, f.Channel.Link}, " ")}
	if !slices.Equal(got.Logs, wantLogs) {
		t.Fatalf("logs = %q, want %q", got.Logs, wantLogs)
	}

	if got := readDatabaseState(t, svc.Repo.DB, f.ID); got != before {
		t.Fatalf("database after trial execution = %+v, want %+v", got, before)
	}
}

func TestRunFiltered(t *testing.T) {
	svc, f := newService(t)
	got, err := svc.Run(t.Context(), f.ID, `function process() return nil end`, item.Item{Title: "Original"})
	if err != nil || got.Status != item.StatusFiltered || got.Output != nil || got.Error != nil {
		t.Fatalf("filtered outcome = %+v, error = %v", got, err)
	}

	if got.Logs == nil || len(got.Logs) != 0 {
		t.Fatalf("logs = %#v, want an empty list", got.Logs)
	}
}

func TestRunFailed(t *testing.T) {
	svc, f := newService(t)
	code := `function process(item, ctx)
  ctx.log('before failure')
  item.description = '<p>Edited</p>'
  error('draft failure')
end`
	input := item.Item{Title: "Original", Description: "<p>Original</p><script>bad()</script>"}
	got, err := svc.Run(t.Context(), f.ID, code, input)
	if err != nil || got.Status != item.StatusFailed || got.Error == nil || !strings.Contains(*got.Error, "draft failure") {
		t.Fatalf("failed outcome = %+v, error = %v", got, err)
	}

	want := item.Item{Title: "Original", Description: "<p>Original</p>", Categories: []string{}}
	if !reflect.DeepEqual(got.Output, &want) || !slices.Equal(got.Logs, []string{"before failure"}) {
		t.Fatalf("failure output = %+v, logs = %q, want %+v and failure log", got.Output, got.Logs, want)
	}
}

func TestRunGate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, f := newService(t)
		entered := make(chan string, 3)
		release := make(chan struct{})
		svc.Exec = executorFunc(func(_ context.Context, req sandbox.Request) sandbox.Result {
			if req.Item.Categories == nil {
				t.Error("executor received nil categories")
			}

			entered <- req.Code
			if req.Code == "first" {
				<-release
			}

			return sandbox.Result{Status: item.StatusProcessed, Output: req.Item}
		})
		first := startRun(t.Context(), svc, f.ID, "first")
		if got := <-entered; got != "first" {
			t.Errorf("first execution = %q, want first", got)
		}

		second := startRun(t.Context(), svc, f.ID, "second")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		canceled := startRun(ctx, svc, f.ID, "canceled")
		synctest.Wait()
		if len(entered) != 0 {
			t.Error("another draft reached the executor while the first was blocked")
		}

		cancel()
		synctest.Wait()
		select {
		case err := <-canceled:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("queued cancellation = %v, want context.Canceled", err)
			}
		default:
			t.Error("canceled run is still waiting for the gate")
		}

		close(release)
		synctest.Wait()
		if len(entered) != 1 || <-entered != "second" {
			t.Error("only the second draft should execute after release")
		}

		for _, done := range []<-chan error{first, second} {
			if err := <-done; err != nil {
				t.Errorf("run error = %v", err)
			}
		}
	})
}

func TestRunAdmissionTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, f := newService(t)
		started := make(chan context.Context, 1)
		release := make(chan struct{})
		svc.Exec = executorFunc(func(ctx context.Context, req sandbox.Request) sandbox.Result {
			if req.Code == "first" {
				started <- ctx
				<-release
			} else {
				t.Error("busy draft reached the executor")
			}

			return sandbox.Result{Status: item.StatusFiltered}
		})
		first := startRun(t.Context(), svc, f.ID, "first")
		defer func() {
			close(release)
			if err := <-first; err != nil {
				t.Errorf("admitted run error = %v", err)
			}
		}()
		executionCtx := <-started
		busy := startRun(t.Context(), svc, f.ID, "busy")
		synctest.Wait()
		time.Sleep(4 * time.Second)
		synctest.Wait()
		select {
		case err := <-busy:
			t.Fatalf("queued run returned before five seconds: %v", err)
		default:
		}

		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case err := <-busy:
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Code != apperr.CodeRateLimited || appErr.Message == "" {
				t.Errorf("busy error = %#v, want a rate-limited application error with a message", err)
			}
		default:
			t.Error("busy run is still waiting after five seconds")
		}

		if err := executionCtx.Err(); err != nil {
			t.Errorf("admitted execution context ended after five seconds: %v", err)
		}
	})
}

func startRun(ctx context.Context, svc *trial.Service, feedID, code string) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := svc.Run(ctx, feedID, code, item.Item{})
		done <- err
	}()

	return done
}

func newService(t *testing.T) (*trial.Service, feed.Feed) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	repo := &feed.Repo{DB: db, Clock: clock.NewFake(time.Unix(1_000, 0)), NewID: ids.Sequence()}
	f, err := repo.Create(t.Context(), feed.Input{
		Name:    "Feed name",
		Source:  source.Source{Kind: source.KindRSSURL, Value: "https://example.com/rss"},
		Channel: source.Channel{Title: "Channel title", Link: "https://example.com/"},
	})
	if err != nil {
		t.Fatal(err)
	}

	return &trial.Service{Repo: repo, Exec: sandbox.Runner{}}, f
}

type databaseState struct {
	tracked, jobs, outputs, feeds, processors int
	nextFetchAt                               int64
}

func readDatabaseState(t *testing.T, db *store.DB, feedID string) databaseState {
	t.Helper()
	var state databaseState
	err := db.Read.QueryRowContext(t.Context(), `SELECT (SELECT COUNT(*) FROM tracked_items),
		(SELECT COUNT(*) FROM jobs), (SELECT COUNT(*) FROM output_items),
		(SELECT COUNT(*) FROM feed_state), (SELECT COUNT(*) FROM feed_processors),
		(SELECT next_fetch_at FROM feed_state WHERE feed_id = ?)`, feedID).
		Scan(&state.tracked, &state.jobs, &state.outputs, &state.feeds, &state.processors, &state.nextFetchAt)
	if err != nil {
		t.Fatal(err)
	}

	return state
}
