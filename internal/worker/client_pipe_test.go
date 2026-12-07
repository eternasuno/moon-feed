package worker_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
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
	return worker.Start{Code: code, Limits: sandbox.DefaultLimits, SelfURL: "https://example.test/rss/pipe.xml"}
}

const pipeChannel = `
	local function channel(title)
		return {title = title, link = "https://example.test/", description = "Updates", items = {}}
	end
`

func assertPipeTitle(t *testing.T, result worker.Result, title string, itemCount int) {
	t.Helper()
	if result.Err != nil || result.ItemCount != itemCount || !strings.Contains(string(result.XML), "<title>"+title+"</title>") {
		t.Fatalf("Run error = %v, item count = %d, XML = %s, want %d items and title %q",
			result.Err, result.ItemCount, result.XML, itemCount, title)
	}
}

func TestClientPipeOutputError(t *testing.T) {
	client := pipeClient(nil)
	start := pipeScript(`return {link="",description="",items={}}`)
	result := client.Run(t.Context(), &pipeHost{}, start)
	var outputErr *worker.OutputError
	if !errors.As(result.Err, &outputErr) {
		t.Fatalf("Run error = %T (%v), want *worker.OutputError", result.Err, result.Err)
	}

	if got := outputErr.Error(); got != "title: missing" {
		t.Fatalf("Run error = %q, want %q", got, "title: missing")
	}
}

func TestClientPipeHostCalls(t *testing.T) {
	client := pipeClient(nil)
	host := &pipeHost{cache: make(map[string][]byte)}
	result := client.Run(t.Context(), host, pipeScript(pipeChannel+`
		ctx.log("starting", 1)
		local miss = ctx.cache("key", function() return false end)
		local hit = ctx.cache("key", function() error("hit called callback") end)
		local first = ctx.cache("over budget", function() return "first" end)
		local second = ctx.cache("over budget", function() return "second" end)
		local answer = ctx.llm("prompt", {system = "system"})
		ctx.log(answer)
		assert(miss == false and hit == false and first == "first" and second == "second")
		return channel(answer)
	`))
	assertPipeTitle(t, result, "answer", 0)
	if result.Feed != nil {
		t.Fatalf("scheduled run returned feed %#v", result.Feed)
	}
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

	result = client.Run(t.Context(), host, pipeScript(pipeChannel+`
		local value, err = ctx.llm("prompt")
		assert(value == nil)
		return channel(err)
	`))
	assertPipeTitle(t, result, "llm unavailable", 0)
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
	result := make(chan worker.Result, 1)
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
	first := pipeScript(pipeChannel + `return channel("first")`)
	first.WantFeed = true
	result := client.Run(t.Context(), host, first)
	assertPipeTitle(t, result, "first", 0)
	if result.Feed == nil || result.Feed.Title != "first" || result.Feed.Items == nil || len(result.Feed.Items) != 0 {
		t.Fatalf("trial feed = %#v, want first with an empty items array", result.Feed)
	}

	second := client.Run(t.Context(), host, pipeScript(pipeChannel+`return channel("second")`))
	assertPipeTitle(t, second, "second", 0)
	if second.Feed != nil {
		t.Fatalf("second run unexpectedly returned feed %#v", second.Feed)
	}
}
