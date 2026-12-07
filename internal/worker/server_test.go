package worker

import (
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

type workerTransport func(*http.Request) (*http.Response, error)

func (f workerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type scriptedCall struct {
	want     call
	response frame
}

func serveScript(t *testing.T, start Start, transport workerTransport, calls ...scriptedCall) (done, []string) {
	t.Helper()
	childIn, parentOut := io.Pipe()
	parentIn, childOut := io.Pipe()
	serveErr := make(chan error, 1)
	deps := ServeDeps{
		Clock: clock.NewFake(time.UnixMilli(123456789)),
		Fetchers: HTTPFetchers(func(bool) *http.Client {
			return &http.Client{Transport: transport}
		}, &http.Client{Transport: transport}),
	}
	go func() {
		defer func() { _ = childIn.Close() }()
		defer func() { _ = childOut.Close() }()
		serveErr <- Serve(t.Context(), deps, childIn, childOut)
	}()
	defer func() {
		_ = parentOut.Close()
		_ = parentIn.Close()
		if err := <-serveErr; err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	if err := writeFrame(parentOut, &frame{Kind: kindStart, Start: start}, startFrameLimit); err != nil {
		t.Fatalf("write Start: %v", err)
	}

	return readScriptFrames(t, parentIn, parentOut, frameLimit(start.Limits), calls)
}

func readScriptFrames(t *testing.T, r io.Reader, w io.Writer, limit uint64, calls []scriptedCall) (done, []string) {
	t.Helper()
	var logs []string
	for {
		f, err := readFrame(r, limit)
		if err != nil {
			t.Fatalf("read child frame: %v", err)
		}

		switch f.Kind {
		case kindCall:
			if len(calls) == 0 {
				t.Fatalf("unexpected call for method %d", f.Call.Method)
			}

			step := calls[0]
			calls = calls[1:]
			if !reflect.DeepEqual(f.Call, step.want) {
				t.Fatalf("call = %+v, want %+v", f.Call, step.want)
			}

			if err := writeFrame(w, &step.response, limit); err != nil {
				t.Fatalf("write reply: %v", err)
			}
		case kindLog:
			logs = append(logs, f.Log)
		case kindDone:
			if len(calls) != 0 {
				t.Fatalf("received Done with %d expected calls remaining: %s", len(calls), f.Done.Err)
			}

			return f.Done, logs
		default:
			t.Fatalf("unexpected child frame kind %d", f.Kind)
		}
	}
}

func workerScript(code string) Start {
	return Start{Code: code, Limits: sandbox.DefaultLimits}
}

func assertWorkerValue(t *testing.T, result done, want any) {
	t.Helper()
	if result.Failed || result.Err != "" {
		t.Fatalf("unexpected Done error: %q", result.Err)
	}

	value, err := luavalue.Decode(result.Value)
	if err != nil || !reflect.DeepEqual(value, want) {
		t.Fatalf("decode Done = %#v, %v, want %#v", value, err, want)
	}
}

func assertWorkerError(t *testing.T, result done, want string) {
	t.Helper()
	if !result.Failed || !strings.Contains(result.Err, want) {
		t.Fatalf("Done failed = %t, error = %q, want failure containing %q", result.Failed, result.Err, want)
	}
}

func TestServeResult(t *testing.T) {
	result, _ := serveScript(t, workerScript(`return {7, 1.0, "text", {}}`), nil)
	assertWorkerValue(t, result, []any{int64(7), float64(1), "text", []any{}})
}

func TestServeScriptError(t *testing.T) {
	result, _ := serveScript(t, workerScript(`error("boom")`), nil)
	assertWorkerError(t, result, "script:1: boom")
}

func TestServeLogs(t *testing.T) {
	result, logs := serveScript(t, workerScript(`ctx.log("first"); ctx.log("second"); return {}`), nil)
	assertWorkerValue(t, result, []any{})
	if !reflect.DeepEqual(logs, []string{"first", "second"}) {
		t.Fatalf("log frames before Done = %q", logs)
	}
}

func TestServeCache(t *testing.T) {
	start := workerScript(`
		local miss = ctx.cache("miss", function() return 7 end)
		local hit = ctx.cache("hit", function() error("cache hit executed callback") end)
		return {miss, hit}
	`)
	result, _ := serveScript(t, start, nil,
		scriptedCall{call{Method: methodCacheGet, Key: "miss"}, frame{Kind: kindReply}},
		scriptedCall{call{Method: methodCachePut, Key: "miss", Data: []byte("7")}, frame{Kind: kindReply, Reply: reply{Stored: true}}},
		scriptedCall{call{Method: methodCacheGet, Key: "hit"}, frame{Kind: kindReply, Reply: reply{Found: true, Data: []byte(`"cached"`)}}},
	)
	assertWorkerValue(t, result, []any{int64(7), "cached"})
}

func TestServeCacheError(t *testing.T) {
	start := workerScript(`return {ctx.cache("key", function() error("cache error executed callback") end)}`)
	result, _ := serveScript(t, start, nil, scriptedCall{
		want:     call{Method: methodCacheGet, Key: "key"},
		response: frame{Kind: kindReply, Reply: reply{Failed: true, Err: "cache unavailable"}},
	})
	if !result.Failed || result.Err != "cache unavailable" {
		t.Fatalf("Done failed = %t, error = %q, want cache unavailable", result.Failed, result.Err)
	}
}

func TestServeWrongReplyKind(t *testing.T) {
	start := workerScript(`return {ctx.cache("key", function() return 7 end)}`)
	result, _ := serveScript(t, start, nil, scriptedCall{
		want:     call{Method: methodCacheGet, Key: "key"},
		response: frame{Kind: kindLog, Log: "unexpected reply"},
	})
	if !result.Failed {
		t.Fatal("expected failed Done after the wrong reply kind")
	}
}

func TestServeLLM(t *testing.T) {
	start := workerScript(`
		local text = ctx.llm("prompt", {system = "system"})
		local value, err = ctx.llm("retry")
		assert(value == nil)
		return {text, err}
	`)
	result, _ := serveScript(t, start, nil,
		scriptedCall{call{Method: methodLLM, LLM: model.LLMRequest{Prompt: "prompt", System: "system"}}, frame{Kind: kindReply, Reply: reply{Text: "answer"}}},
		scriptedCall{call{Method: methodLLM, LLM: model.LLMRequest{Prompt: "retry"}}, frame{Kind: kindReply, Reply: reply{Failed: true, Err: "llm unavailable"}}},
	)
	assertWorkerValue(t, result, []any{"answer", "llm unavailable"})
}

func TestServeOversizedLLM(t *testing.T) {
	start := workerScript(`
		local prompt = string.rep("a", 8 * 1024 * 1024)
		local system = string.rep("b", 8 * 1024 * 1024 + 1)
		local value, err = ctx.llm(prompt, {system = system})
		assert(value == nil)
		return {err}
	`)
	start.Limits.Memory = 128 << 20
	result, _ := serveScript(t, start, nil)
	assertWorkerValue(t, result, []any{"llm request too large"})
}

func workerFeedScript(code string) Start {
	start := workerScript(code)
	start.Settings.UserAgent = "Moonfeed worker fixture"
	start.Feeds = []model.Feed{
		{ID: "first-id", Name: "First", URL: "https://feeds.example/first", MaxItems: 1},
		{ID: "second-id", Name: "Second", URL: "https://feeds.example/second", MaxItems: 1},
	}

	return start
}

func workerRSS(title string) string {
	return `<rss version="2.0"><channel><title>` + title + `</title><item><title>Entry</title></item></channel></rss>`
}

func workerResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestServeFeeds(t *testing.T) {
	start := workerFeedScript(`
		local feeds = ctx.feeds()
		assert(#feeds == 2)
		return {{feeds[1].id, feeds[1].name, feeds[1].title}, {feeds[2].id, feeds[2].name, feeds[2].title}}
	`)
	result, _ := serveScript(t, start, func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("User-Agent"); got != start.Settings.UserAgent {
			t.Errorf("User-Agent = %q, want %q", got, start.Settings.UserAgent)
		}

		return workerResponse(http.StatusOK, workerRSS(req.URL.Path)), nil
	})
	assertWorkerValue(t, result, []any{
		[]any{"first-id", "First", "/first"},
		[]any{"second-id", "Second", "/second"},
	})
}

func TestServeFeedFetchError(t *testing.T) {
	start := workerFeedScript(`return ctx.feeds()`)
	start.Feeds = start.Feeds[:1]
	result, _ := serveScript(t, start, func(*http.Request) (*http.Response, error) {
		return workerResponse(http.StatusServiceUnavailable, ""), nil
	})
	assertWorkerError(t, result, `feed "First": upstream returned HTTP 503`)
}

func TestServeFeedBudget(t *testing.T) {
	start := workerFeedScript(`return ctx.feeds()`)
	start.Limits.Memory = 1 << 20
	body := workerRSS(strings.Repeat("x", 600<<10))
	result, _ := serveScript(t, start, func(*http.Request) (*http.Response, error) {
		return workerResponse(http.StatusOK, body), nil
	})
	assertWorkerError(t, result, "feed data exceeds the memory limit (1 MiB)")
}

func TestServeFeedPanic(t *testing.T) {
	start := workerFeedScript(`ctx.log("before"); return ctx.feeds()`)
	result, logs := serveScript(t, start, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/first" {
			panic("feed fixture panic")
		}

		return workerResponse(http.StatusOK, workerRSS("Second")), nil
	})
	if !result.Failed || !strings.HasPrefix(result.Err, "internal script engine error: feed fixture panic") {
		t.Fatalf("Done failed = %t, error = %q, want feed panic", result.Failed, result.Err)
	}

	if !reflect.DeepEqual(logs, []string{"before"}) {
		t.Fatalf("log frames before Done = %q", logs)
	}
}

func TestServeNow(t *testing.T) {
	result, _ := serveScript(t, workerScript(`return {ctx.now()}`), nil)
	assertWorkerValue(t, result, []any{int64(123456789)})
}

func TestServeExpiredDeadline(t *testing.T) {
	start := workerScript(`return {}`)
	start.HasDeadline = true
	start.DeadlineUnixMilli = 1
	result, _ := serveScript(t, start, nil)
	assertWorkerError(t, result, "run deadline exceeded: context deadline exceeded")
}
