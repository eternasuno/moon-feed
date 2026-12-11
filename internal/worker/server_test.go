package worker

import (
	"bytes"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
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

type scriptResult struct {
	done
	XML []byte
}

func serveScript(t *testing.T, start Start, transport workerTransport, calls ...scriptedCall) (scriptResult, []string) {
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

func readScriptFrames(t *testing.T, r io.Reader, w io.Writer, limit uint64, calls []scriptedCall) (scriptResult, []string) {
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

			xml := make([]byte, f.Done.XMLBytes)
			if _, err := io.ReadFull(r, xml); err != nil {
				t.Fatalf("read XML trailer: %v", err)
			}

			return scriptResult{done: f.Done, XML: xml}, logs
		default:
			t.Fatalf("unexpected child frame kind %d", f.Kind)
		}
	}
}

func workerScript(code string) Start {
	return Start{Code: code, Limits: sandbox.DefaultLimits, SelfURL: "https://example.test/rss/worker.xml"}
}

const workerChannel = `
	local function channel(title, items)
		return {title = title, link = "https://example.test/", description = "Updates", items = items or {}}
	end
`

func assertWorkerRSS(t *testing.T, result scriptResult, itemCount int, fragments ...string) {
	t.Helper()
	if result.Failed || result.Err != "" || result.ItemCount != itemCount {
		t.Fatalf("Done failed = %t, error = %q, item count = %d, want success with %d items",
			result.Failed, result.Err, result.ItemCount, itemCount)
	}

	for _, fragment := range fragments {
		if !bytes.Contains(result.XML, []byte(fragment)) {
			t.Errorf("XML = %s, missing %q", result.XML, fragment)
		}
	}
}

func assertWorkerError(t *testing.T, result scriptResult, want string) {
	t.Helper()
	if result.XMLBytes != 0 {
		t.Errorf("failed Done announced %d XML bytes", result.XMLBytes)
	}

	if !result.Failed || !strings.Contains(result.Err, want) {
		t.Fatalf("Done failed = %t, error = %q, want failure containing %q", result.Failed, result.Err, want)
	}
}

func TestServeResult(t *testing.T) {
	start := workerScript(workerChannel + `return channel("News", {{
		guid = "headline", title = "Headline", link = "https://example.test/item", description = "Summary", pubDate = 0,
	}})`)
	start.WantFeed = true
	result, _ := serveScript(t, start, nil)
	assertWorkerRSS(t, result, 1, "<title>News</title>", `<guid isPermaLink="false">headline</guid>`,
		`href="`+start.SelfURL+`"`, "<lastBuildDate>Fri, 02 Jan 1970 10:17:36 +0000</lastBuildDate>")
	want := rss.Channel{Title: "News", Link: "https://example.test/", Description: "Updates", Items: []rss.Item{
		{GUID: "headline", Title: "Headline", Link: "https://example.test/item", Description: "Summary", PubDate: 0},
	}}
	if !result.HasFeed || !reflect.DeepEqual(result.Feed, want) || result.BuiltUnixMilli != 123456789 {
		t.Fatalf("Done has feed %t, feed = %#v, build time = %d", result.HasFeed, result.Feed, result.BuiltUnixMilli)
	}
}

func TestServeInvalidReturn(t *testing.T) {
	result, _ := serveScript(t, workerScript(`return {link = "", description = "", items = {}}`), nil)
	assertWorkerError(t, result, "title: missing")
}

func TestWriteOversizedXML(t *testing.T) {
	var wire bytes.Buffer
	conn := childConn{w: &wire, limit: testFrameLimit}
	const limit = 6
	if err := writeDone(conn, done{ItemCount: 1}, []byte("<rss />"), limit); err != nil {
		t.Fatal(err)
	}

	got, err := readFrame(&wire, testFrameLimit)
	if err != nil {
		t.Fatal(err)
	}

	want := frame{Kind: kindDone, Done: done{Failed: true, Output: true, Err: "rendered RSS is too large to store"}}
	assertFrameEqual(t, got, want)
	if wire.Len() != 0 {
		t.Fatalf("unexpected trailing data after failed Done: %d bytes", wire.Len())
	}
}

func TestServeScriptError(t *testing.T) {
	result, _ := serveScript(t, workerScript(`error("boom")`), nil)
	assertWorkerError(t, result, "script:1: boom")
}

func TestServeLogs(t *testing.T) {
	result, logs := serveScript(t, workerScript(workerChannel+`ctx.log("first"); ctx.log("second"); return channel("Logged")`), nil)
	assertWorkerRSS(t, result, 0, "<title>Logged</title>")
	if result.HasFeed || !reflect.DeepEqual(result.Feed, rss.Channel{}) {
		t.Fatalf("unexpected feed in scheduled Done: %#v", result.Feed)
	}
	if !reflect.DeepEqual(logs, []string{"first", "second"}) {
		t.Fatalf("log frames before Done = %q", logs)
	}
}

func TestServeCache(t *testing.T) {
	start := workerScript(workerChannel + `
		local miss = ctx.cache("miss", function() return 7 end)
		local hit = ctx.cache("hit", function() error("cache hit executed callback") end)
		assert(miss == 7 and math.type(miss) == "integer")
		return channel(hit)
	`)
	result, _ := serveScript(t, start, nil,
		scriptedCall{call{Method: methodCacheGet, Key: "miss"}, frame{Kind: kindReply}},
		scriptedCall{call{Method: methodCachePut, Key: "miss", Data: []byte("7")}, frame{Kind: kindReply, Reply: reply{Stored: true}}},
		scriptedCall{call{Method: methodCacheGet, Key: "hit"}, frame{Kind: kindReply, Reply: reply{Found: true, Data: []byte(`"cached"`)}}},
	)
	assertWorkerRSS(t, result, 0, "<title>cached</title>")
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
	start := workerScript(workerChannel + `
		local text = ctx.llm.generate("prompt", {system = "system"})
		local value, err = ctx.llm.generate("retry")
		assert(value == nil and err == "llm unavailable")
		return channel(text)
	`)
	result, _ := serveScript(t, start, nil,
		scriptedCall{call{Method: methodLLM, LLM: model.LLMRequest{Prompt: "prompt", System: "system"}}, frame{Kind: kindReply, Reply: reply{Text: "answer"}}},
		scriptedCall{call{Method: methodLLM, LLM: model.LLMRequest{Prompt: "retry"}}, frame{Kind: kindReply, Reply: reply{Failed: true, Err: "llm unavailable"}}},
	)
	assertWorkerRSS(t, result, 0, "<title>answer</title>")
}

func TestServeOversizedLLM(t *testing.T) {
	start := workerScript(workerChannel + `
		local prompt = string.rep("a", 8 * 1024 * 1024)
		local system = string.rep("b", 8 * 1024 * 1024 + 1)
		local value, err = ctx.llm.generate(prompt, {system = system})
		assert(value == nil)
		return channel(err)
	`)
	start.Limits.Memory = 128 << 20
	result, _ := serveScript(t, start, nil)
	assertWorkerRSS(t, result, 0, "<title>llm request too large</title>")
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
	start := workerFeedScript(workerChannel + `
		local feeds = ctx.feeds()
		assert(#feeds == 2)
		local items = {}
		for i, feed in ipairs(feeds) do
			items[i] = {guid = feed.id, title = feed.name, link = "", description = feed.title, pubDate = 0}
		end
		return channel("Feeds", items)
	`)
	result, _ := serveScript(t, start, func(req *http.Request) (*http.Response, error) {
		if got := req.Header.Get("User-Agent"); got != start.Settings.UserAgent {
			t.Errorf("User-Agent = %q, want %q", got, start.Settings.UserAgent)
		}

		return workerResponse(http.StatusOK, workerRSS(req.URL.Path)), nil
	})
	const first = `<guid isPermaLink="false">first-id</guid><title>First</title><link></link><description>/first</description>`
	const second = `<guid isPermaLink="false">second-id</guid><title>Second</title><link></link><description>/second</description>`
	assertWorkerRSS(t, result, 2, first, second)
	xml := string(result.XML)
	if strings.Index(xml, first) >= strings.Index(xml, second) {
		t.Fatalf("RSS items are out of feed order: %s", xml)
	}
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
	result, _ := serveScript(t, workerScript(workerChannel+`return channel(tostring(ctx.time.now()))`), nil)
	assertWorkerRSS(t, result, 0, "<title>123456789</title>")
}

func TestServeExpiredDeadline(t *testing.T) {
	start := workerScript(`return {}`)
	start.HasDeadline = true
	start.DeadlineUnixMilli = 1
	result, _ := serveScript(t, start, nil)
	assertWorkerError(t, result, "run deadline exceeded: context deadline exceeded")
}
