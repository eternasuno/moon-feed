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
	persistRetry = 5 * time.Second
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

	_, err := s.fetchBatch(ctx, nil)

	return err
}

func (s *Scheduler) fetchBatch(ctx context.Context, skipped []string) ([]string, error) {
	due, err := s.reserveDue(ctx, skipped)
	if err != nil {
		return nil, err
	}

	failed := make(chan string, len(due))
	var batch sync.WaitGroup
	for _, f := range due {
		batch.Go(func() {
			if err := s.fetch(ctx, f.FeedID); err != nil && ctx.Err() == nil {
				s.logger().ErrorContext(ctx, "persist or recheck fetch", "feed_id", f.FeedID, "error", err)
				failed <- f.FeedID
			}
		})
	}

	batch.Wait()
	close(failed)

	var retry []string
	for id := range failed {
		retry = append(retry, id)
	}

	return retry, nil
}

func (s *Scheduler) reserveDue(ctx context.Context, skipped []string) ([]feed.Due, error) {
	// A fetch finishing during the query must keep its reservation until we have filtered the snapshot.
	s.mu.Lock()
	defer s.mu.Unlock()

	due, err := s.Repo.DueFeeds(ctx, dueBatchSize, skipped...)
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

func (s *Scheduler) fetch(ctx context.Context, id string) error {
	defer func() {
		s.mu.Lock()
		delete(s.inFlight, id)
		s.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	}

	f, due, err := s.Repo.DueFeed(ctx, id)
	if err != nil || !due {
		return err
	}

	res, readErr := s.Reader.Read(ctx, f.Source)
	if err := ctx.Err(); err != nil {
		return err
	}

	fallback := s.Settings().Global
	if readErr != nil {
		return s.Repo.ApplyDueFailure(ctx, f, readErr.Error(), fallback)
	}

	n, err := s.Repo.ApplyDueSuccess(ctx, f, res.Entries, fallback)
	if n > 0 && s.OnDispatch != nil {
		s.OnDispatch()
	}

	return err
}

func (s *Scheduler) run(ctx context.Context) {
	retries := make(map[string]time.Time)
	for ctx.Err() == nil {
		skipped, _ := pendingFetchRetries(retries, s.Clock.Now())
		failed, err := s.fetchBatch(ctx, skipped)
		if ctx.Err() != nil {
			return
		}

		now := s.Clock.Now()
		for _, id := range failed {
			retries[id] = now.Add(persistRetry)
		}

		wait := persistRetry
		if err != nil {
			s.logger().ErrorContext(ctx, "fetch due feeds", "error", err)
		} else {
			skipped, retryWait := pendingFetchRetries(retries, now)
			wait = min(retryWait, s.pollWait(ctx, skipped))
		}

		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-s.Clock.After(wait):
		}
	}
}

func pendingFetchRetries(retries map[string]time.Time, now time.Time) ([]string, time.Duration) {
	var skipped []string
	wait := maxPollWait
	for id, retryAt := range retries {
		if !retryAt.After(now) {
			delete(retries, id)

			continue
		}

		skipped = append(skipped, id)
		wait = min(wait, retryAt.Sub(now))
	}

	return skipped, wait
}

func (s *Scheduler) pollWait(ctx context.Context, skipped []string) time.Duration {
	next, found, err := s.Repo.NextFetchAt(ctx, skipped...)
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
