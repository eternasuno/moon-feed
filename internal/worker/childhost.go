package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/model"
)

// maxLLMRequestBytes caps the combined prompt and system text per issue #1.
const maxLLMRequestBytes = 16 << 20

type childHost struct {
	conn        childConn
	clock       clock.Clock
	feedFetcher FeedFetcher
	PageFetcher
	feeds  []model.Feed
	memory uint64
}

func (h *childHost) Now() int64 {
	return h.clock.Now().UnixMilli()
}

func (h *childHost) Sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-h.clock.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *childHost) CacheGet(_ context.Context, key string) ([]byte, bool, error) {
	reply, err := h.conn.call(call{Method: methodCacheGet, Key: key})

	return reply.Data, reply.Found, err
}

func (h *childHost) CachePut(_ context.Context, key string, data []byte) (bool, error) {
	reply, err := h.conn.call(call{Method: methodCachePut, Key: key, Data: data})

	return reply.Stored, err
}

func (h *childHost) LLM(_ context.Context, req model.LLMRequest) (string, error) {
	if len(req.Prompt)+len(req.System) > maxLLMRequestBytes {
		return "", errors.New("llm request too large")
	}

	reply, err := h.conn.call(call{Method: methodLLM, LLM: req})

	return reply.Text, err
}

func (h *childHost) Decide(_ context.Context, req model.DecisionRequest) ([]byte, error) {
	if len(req.State)+len(req.Questions)+len(req.Model) > maxLLMRequestBytes {
		return nil, errors.New("decision request too large")
	}

	reply, err := h.conn.call(call{Method: methodDecide, Decide: req})

	return reply.Data, err
}

func (h *childHost) Log(line string) {
	_ = h.conn.write(&frame{Kind: kindLog, Log: line})
}

// childConn is used only by the Lua thread during execution.
type childConn struct {
	r     io.Reader
	w     io.Writer
	limit uint64
}

func (c childConn) write(f *frame) error {
	return writeFrame(c.w, f, c.limit)
}

func (c childConn) call(req call) (reply, error) {
	if err := c.write(&frame{Kind: kindCall, Call: req}); err != nil {
		return reply{}, err
	}

	f, err := readFrame(c.r, c.limit)
	if err != nil {
		return reply{}, err
	}

	if f.Kind != kindReply {
		return reply{}, fmt.Errorf("expected worker reply frame, got kind %d", f.Kind)
	}

	if f.Reply.Failed {
		return reply{}, errors.New(f.Reply.Err)
	}

	return f.Reply, nil
}
