// Package trial previews a draft script on ad hoc feed samples.
package trial

import (
	"context"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/source"
)

// SourceReader reads a feed source; *source.Reader implements it.
type SourceReader interface {
	Read(ctx context.Context, src source.Source) (source.Result, error)
}

// Executor runs one script request; sandbox.Runner implements it.
type Executor interface {
	Run(ctx context.Context, req sandbox.Request) sandbox.Result
}

// Service previews drafts without writing to the feed store.
type Service struct {
	Repo   *feed.Repo
	Reader SourceReader
	Exec   Executor

	gateOnce sync.Once
	gate     chan struct{}
}

// Outcome shows what a trial would publish alongside the script's diagnostics.
type Outcome struct {
	Status item.Status `json:"status"`
	Output *item.Item  `json:"output"`
	Error  *string     `json:"error"`
	Logs   []string    `json:"logs"`
}

// Samples reads up to three items from the current source in list order.
func (s *Service) Samples(ctx context.Context, feedID string) ([]item.Item, error) {
	f, err := s.Repo.Get(ctx, feedID)
	if err != nil {
		return nil, err
	}

	res, err := s.Reader.Read(ctx, f.Source)
	if err != nil {
		return nil, err
	}

	entries := res.Entries[:min(3, len(res.Entries))]
	samples := make([]item.Item, len(entries))
	for i, entry := range entries {
		samples[i] = entry.Item
	}

	return samples, nil
}

// Run waits up to five seconds for the trial slot and executes the draft once.
func (s *Service) Run(ctx context.Context, feedID, code string, it item.Item) (Outcome, error) {
	f, err := s.Repo.Get(ctx, feedID)
	if err != nil {
		return Outcome{}, err
	}

	info := sandbox.FeedInfo{Name: f.Name, Title: f.Channel.Title, Link: f.Channel.Link}
	if f.Source.Kind == source.KindRSSURL {
		info.URL = f.Source.Value
	}

	s.gateOnce.Do(func() { s.gate = make(chan struct{}, 1) })
	admissionCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-admissionCtx.Done():
	}

	admissionErr := admissionCtx.Err()
	cancel()
	if err := ctx.Err(); err != nil {
		return Outcome{}, err
	}

	if admissionErr != nil {
		return Outcome{}, &apperr.Error{Code: apperr.CodeRateLimited, Message: "trial runner is busy"}
	}

	if it.Categories == nil {
		it.Categories = []string{}
	}

	res := s.Exec.Run(ctx, sandbox.Request{Code: code, Item: it, Feed: info})

	return previewOutcome(res, it), nil
}

func previewOutcome(res sandbox.Result, input item.Item) Outcome {
	out := Outcome{Status: res.Status, Logs: res.Logs}
	if out.Logs == nil {
		out.Logs = []string{}
	}

	switch res.Status {
	case item.StatusProcessed:
		clean := item.Sanitize(res.Output)
		out.Output = &clean
	case item.StatusFailed:
		clean := item.Sanitize(input)
		out.Output = &clean
		out.Error = &res.Error
	}

	return out
}
