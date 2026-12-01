package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const (
	dueBatchSize = 100
	fetchLimit   = 4
	maxPollWait  = 30 * time.Second
)

// Scheduler fetches due feeds and dispatches work after successful commits.
type Scheduler struct {
	Repo       *feed.Repo
	Reader     SourceReader
	Settings   func() settings.Settings
	Clock      clock.Clock
	Logger     *slog.Logger
	OnDispatch func()

	initOnce sync.Once
	wake     chan struct{}
	slots    chan struct{}
	work     sync.WaitGroup
	mu       sync.Mutex
	inFlight map[string]struct{}
}

func (s *Scheduler) init() {
	s.initOnce.Do(func() {
		s.wake = make(chan struct{}, 1)
		s.slots = make(chan struct{}, fetchLimit)
		s.inFlight = make(map[string]struct{})
	})
}

// Start launches the fetch loop. Cancel ctx before waiting for shutdown.
func (s *Scheduler) Start(ctx context.Context) {
	s.init()
	s.work.Go(func() { s.run(ctx) })
}

// Notify wakes the loop so it can check for newly due feeds.
func (s *Scheduler) Notify() {
	s.init()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Wait joins the loop and any active FetchDue calls.
func (s *Scheduler) Wait() {
	s.work.Wait()
}

// FetchDue runs one batch and waits for the fetches it reserved.
func (s *Scheduler) FetchDue(ctx context.Context) error {
	s.init()
	s.work.Add(1)
	defer s.work.Done()

	due, err := s.reserveDue(ctx)
	if err != nil {
		return err
	}

	var batch sync.WaitGroup
	for _, f := range due {
		batch.Go(func() { s.fetch(ctx, f) })
	}

	batch.Wait()

	return nil
}

func (s *Scheduler) reserveDue(ctx context.Context) ([]feed.Due, error) {
	// A fetch finishing during the query must keep its reservation until we have filtered the snapshot.
	s.mu.Lock()
	defer s.mu.Unlock()

	due, err := s.Repo.DueFeeds(ctx, dueBatchSize)
	if err != nil {
		return nil, err
	}

	reserved := due[:0]
	for _, f := range due {
		if _, active := s.inFlight[f.FeedID]; active {
			continue
		}

		s.inFlight[f.FeedID] = struct{}{}
		reserved = append(reserved, f)
	}

	return reserved, nil
}

func (s *Scheduler) fetch(ctx context.Context, f feed.Due) {
	defer func() {
		s.mu.Lock()
		delete(s.inFlight, f.FeedID)
		s.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	}

	if ctx.Err() != nil {
		return
	}

	res, err := s.Reader.Read(ctx, f.Source)
	if err != nil {
		if ctx.Err() != nil {
			return
		}

		if err := s.Repo.ApplyFailure(ctx, f.FeedID, f.Source, err.Error(), s.Settings().Global); err != nil {
			s.logger().ErrorContext(ctx, "apply failed fetch", "feed_id", f.FeedID, "error", err)
		}

		return
	}

	n, err := s.Repo.ApplySuccess(ctx, f.FeedID, f.Source, res.Entries, s.Settings().Global)
	if err != nil {
		s.logger().ErrorContext(ctx, "apply successful fetch", "feed_id", f.FeedID, "error", err)

		return
	}

	if n > 0 && s.OnDispatch != nil {
		s.OnDispatch()
	}
}

func (s *Scheduler) run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := s.FetchDue(ctx); err != nil && ctx.Err() == nil {
			s.logger().ErrorContext(ctx, "fetch due feeds", "error", err)
		}

		if ctx.Err() != nil {
			return
		}

		wait := s.pollWait(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-s.Clock.After(wait):
		}
	}
}

func (s *Scheduler) pollWait(ctx context.Context) time.Duration {
	next, found, err := s.Repo.NextFetchAt(ctx)
	if err != nil && ctx.Err() == nil {
		s.logger().ErrorContext(ctx, "find next fetch time", "error", err)
	}

	if !found {
		return maxPollWait
	}

	return min(maxPollWait, max(0, next.Sub(s.Clock.Now())))
}

func (s *Scheduler) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}

	return slog.Default()
}
