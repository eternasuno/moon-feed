package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/worker"
)

type scriptHost struct {
	runner  *Runner
	claim   Claim
	secrets settings.Settings
	touched map[string]struct{}
	memo    map[string][]byte
	logs    []string
	dbErr   error
}

var _ worker.ParentHost = (*scriptHost)(nil)

// LLM enforces the daily quota and records every dispatched call.
func (h *scriptHost) LLM(ctx context.Context, req model.LLMRequest) (string, error) {
	exceeded, err := h.runner.LLMCalls.Exceeded(ctx)
	if err != nil {
		h.recordDBError(ctx, err)

		return "", err
	}

	if exceeded {
		return "", errors.New("daily token limit exceeded")
	}

	reply, usage, err := h.runner.LLM.Chat(ctx, req)
	if usage.Model == "" {
		return reply, err
	}

	if recordErr := h.runner.LLMCalls.Record(context.WithoutCancel(ctx), h.claim.ScriptID, usage, err); recordErr != nil {
		h.dbErr = recordErr

		return "", recordErr
	}

	return reply, err
}

func (h *scriptHost) CacheGet(ctx context.Context, key string) ([]byte, bool, error) {
	if data, found := h.memo[key]; found {
		return data, true, nil
	}

	if h.claim.ScriptID == "" {
		return nil, false, nil
	}

	limit := h.claim.Limits.MemoryBytes
	data, found, err := h.runner.Cache.LookupWithinLimit(ctx, h.claim.ScriptID, key, limit)
	if errors.Is(err, cache.ErrEntryTooLarge) {
		return nil, false, fmt.Errorf("cache entry for key exceeds the memory limit (%d MiB)", limit/uint64(settings.MiB(1)))
	}

	if err != nil {
		h.recordDBError(ctx, err)
	}

	if found && h.touched != nil {
		h.touched[key] = struct{}{}
	}

	return data, found, err
}

func (h *scriptHost) CachePut(ctx context.Context, key string, data []byte) (bool, error) {
	if h.memo != nil {
		h.memo[key] = data

		return true, nil
	}

	stored, err := h.runner.Cache.Insert(ctx, h.claim.ScriptID, h.claim.RunID, key, data, h.claim.Limits.CacheBytes)
	if err != nil {
		h.recordDBError(ctx, err)
	}

	return stored, err
}

func (h *scriptHost) recordDBError(ctx context.Context, err error) {
	if ctx.Err() != nil && (errors.Is(err, ctx.Err()) || errors.Is(err, sql.ErrTxDone)) {
		return
	}

	h.dbErr = err
}

func (h *scriptHost) Log(line string) {
	h.logs = append(h.logs, h.secrets.Redact(line))
}
