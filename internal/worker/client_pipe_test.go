package worker_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/worker"
	"github.com/eternasuno/moon-feed/internal/worker/workertest"
)

type pipeHost struct {
	events   []string
	cache    map[string][]byte
	cacheErr error
	llmErr   error
}

func (h *pipeHost) CacheGet(_ context.Context, key string) ([]byte, bool, error) {
	h.events = append(h.events, "get "+key)
	data, found := h.cache[key]

	return data, found, h.cacheErr
}

func (h *pipeHost) CachePut(_ context.Context, key string, data []byte) (bool, error) {
	h.events = append(h.events, "put "+key+" "+string(data))
	if key == "over budget" {
		return false, nil
	}

	h.cache[key] = data

	return true, nil
}

func (h *pipeHost) LLM(_ context.Context, req model.LLMRequest) (string, error) {
	h.events = append(h.events, "llm "+req.Prompt+" "+req.System)

	return "answer", h.llmErr
}

func (h *pipeHost) Log(line string) { h.events = append(h.events, "log "+line) }

type pipeTransport func(*http.Request) (*http.Response, error)

func (f pipeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func pipeClient(transport pipeTransport) worker.Client {
	return worker.Client{Spawner: workertest.PipeSpawner{Deps: worker.ServeDeps{
		Clock: clock.NewFake(time.Unix(0, 0)),
		Fetchers: worker.HTTPFetchers(func(bool) *http.Client {
			return &http.Client{Transport: transport}
		}, &http.Client{Transport: transport}),
	}}}
}

func pipeScript(code string) worker.Start {
	return worker.Start{Code: code, Limits: sandbox.DefaultLimits}
}

func assertPipeValue(t *testing.T, result sandbox.Result, want any) {
	t.Helper()
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) || result.Logs != nil {
		t.Fatalf("Run = %#v, want value %#v, nil error and logs", result, want)
	}
}

func TestClientPipeHostCalls(t *testing.T) {
	client := pipeClient(nil)
	host := &pipeHost{cache: make(map[string][]byte)}
	result := client.Run(t.Context(), host, pipeScript(`
		ctx.log("starting", 1)
		local miss = ctx.cache("key", function() return false end)
		local hit = ctx.cache("key", function() error("hit called callback") end)
		local first = ctx.cache("over budget", function() return "first" end)
		local second = ctx.cache("over budget", function() return "second" end)
		local answer = ctx.llm("prompt", {system = "system"})
		ctx.log(answer)
		return {miss, hit, first, second, answer}
	`))
	assertPipeValue(t, result, []any{false, false, "first", "second", "answer"})
	want := []string{
		"log starting 1", "get key", "put key false", "get key", "get over budget",
		`put over budget "first"`, "get over budget", `put over budget "second"`, "llm prompt system", "log answer",
	}
	if !reflect.DeepEqual(host.events, want) {
		t.Fatalf("host events = %q, want %q", host.events, want)
	}
}

func TestClientPipeHostErrors(t *testing.T) {
	client := pipeClient(nil)
	host := &pipeHost{cacheErr: errors.New("cache unavailable"), llmErr: errors.New("llm unavailable")}
	result := client.Run(t.Context(), host, pipeScript(`return {ctx.cache("key", function() error("callback ran") end)}`))
	if result.Err == nil || result.Err.Error() != host.cacheErr.Error() {
		t.Fatalf("cache failure = %v, want %v", result.Err, host.cacheErr)
	}

	result = client.Run(t.Context(), host, pipeScript(`
		local value, err = ctx.llm("prompt")
		assert(value == nil)
		return {err}
	`))
	assertPipeValue(t, result, []any{"llm unavailable"})
}

func TestClientPipeCancelsFetch(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	cause := errors.New("stop fetching")
	entered, returned := make(chan struct{}), make(chan struct{})
	client := pipeClient(func(req *http.Request) (*http.Response, error) {
		close(entered)
		<-req.Context().Done()
		defer close(returned)

		return nil, req.Context().Err()
	})
	result := make(chan sandbox.Result, 1)
	go func() {
		result <- client.Run(ctx, &pipeHost{}, pipeScript(`ctx.fetch("https://192.0.2.1/"); return {}`))
	}()
	<-entered
	cancel(cause)
	if got := <-result; !errors.Is(got.Err, cause) {
		t.Fatalf("Run error = %v, want %v", got.Err, cause)
	}

	select {
	case <-returned:
	default:
		t.Error("fetch transport was still running when Run returned")
	}
}

func TestClientPipeSequentialRuns(t *testing.T) {
	client := pipeClient(nil)
	host := &pipeHost{}
	assertPipeValue(t, client.Run(t.Context(), host, pipeScript(`return {"first"}`)), []any{"first"})
	assertPipeValue(t, client.Run(t.Context(), host, pipeScript(`return {"second"}`)), []any{"second"})
}
