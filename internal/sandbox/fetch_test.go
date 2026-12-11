package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestFetchMapsRequestAndResponse(t *testing.T) {
	var got []model.FetchRequest
	host := &fakeHost{fetch: func(_ context.Context, req model.FetchRequest) (model.FetchResponse, error) {
		got = append(got, req)

		return model.FetchResponse{
			Status: 404, URL: "https://example.test/final", Body: "missing",
			Headers: map[string]string{"content-type": "text/plain"},
		}, nil
	}}
	code := `
		local r = ctx.http.fetch("https://example.test/a", {
			method = "post", headers = { ["X-Key"] = "k" }, body = "q=1", timeout = 1.5,
		})
		ctx.http.fetch("https://example.test/b")
		return { status = r.status, url = r.url, body = r.body, type = r.headers["content-type"] }`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil {
		t.Fatal(result.Err)
	}

	wantValue := map[string]any{
		"status": int64(404), "url": "https://example.test/final", "body": "missing", "type": "text/plain",
	}
	if !reflect.DeepEqual(result.Value, wantValue) {
		t.Errorf("value = %v, want %v", result.Value, wantValue)
	}

	wantRequests := []model.FetchRequest{
		{
			URL: "https://example.test/a", Method: "POST", Headers: map[string]string{"X-Key": "k"},
			Body: "q=1", Timeout: 1500 * time.Millisecond,
		},
		{URL: "https://example.test/b", Method: "GET"},
	}
	if !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests = %+v, want %+v", got, wantRequests)
	}
}

func TestFetchReturnsOrdinaryFailures(t *testing.T) {
	host := &fakeHost{fetch: func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
		return model.FetchResponse{}, errors.New("request failed: connection refused")
	}}
	code := `local r, err = ctx.http.fetch("https://example.test/") return { missing = r == nil, err = err }`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	want := map[string]any{"missing": true, "err": "request failed: connection refused"}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want value %v", result, want)
	}
}

func TestFetchRejectsInvalidArguments(t *testing.T) {
	host := &fakeHost{fetch: func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
		t.Error("host called with invalid arguments")

		return model.FetchResponse{}, nil
	}}
	cases := map[string]string{
		`ctx.http.fetch()`:                           "bad argument",
		`ctx.http.fetch(1)`:                          "url must be a string",
		`ctx.http.fetch("u", "opts")`:                "options must be a table",
		`ctx.http.fetch("u", { method = "PUT" })`:    "method must be GET, POST or HEAD",
		`ctx.http.fetch("u", { timeout = 0 })`:       "timeout must be between 1 and 3600 seconds",
		`ctx.http.fetch("u", { timeout = 0.5 })`:     "timeout must be between 1 and 3600 seconds",
		`ctx.http.fetch("u", { timeout = 1e-10 })`:   "timeout must be between 1 and 3600 seconds",
		`ctx.http.fetch("u", { timeout = 3601 })`:    "timeout must be between 1 and 3600 seconds",
		`ctx.http.fetch("u", { timeout = 0/0 })`:     "timeout must be between 1 and 3600 seconds",
		`ctx.http.fetch("u", { timeout = "5" })`:     `invalid option "timeout"`,
		`ctx.http.fetch("u", { headers = { 1 } })`:   `invalid option "headers"`,
		`ctx.http.fetch("u", { browser = true })`:    `unknown option "browser"`,
		`ctx.http.fetch("u", { retries = 2 })`:       `unknown option "retries"`,
		`ctx.http.fetch("u", { [1] = "positional"})`: `unknown option ""`,
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", host, sandbox.DefaultLimits).Err, want)
		})
	}
}

func TestFetchAcceptsTimeoutBounds(t *testing.T) {
	var got []time.Duration
	host := &fakeHost{fetch: func(_ context.Context, req model.FetchRequest) (model.FetchResponse, error) {
		got = append(got, req.Timeout)

		return model.FetchResponse{}, nil
	}}
	code := `ctx.http.fetch("u", { timeout = 1 }) ctx.http.fetch("u", { timeout = 3600 }) return {}`
	if result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits); result.Err != nil {
		t.Fatal(result.Err)
	}

	if want := []time.Duration{time.Second, time.Hour}; !reflect.DeepEqual(got, want) {
		t.Errorf("timeouts = %v, want %v", got, want)
	}
}

func TestFetchDeadlineFailsRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	host := &fakeHost{fetch: func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
		cancel()

		return model.FetchResponse{}, context.Canceled
	}}
	code := `local r, err = ctx.http.fetch("https://example.test/") return { err = err }`
	assertError(t, sandbox.Run(ctx, code, host, sandbox.DefaultLimits).Err, "run deadline exceeded")
}

const article = `<html><head><title>Moon Notes</title></head><body>
<nav><a href="/">Home</a></nav>
<article><h1>Moon Notes</h1><p class="byline">By Ada</p>
<p>` + "The moon rises over the quiet harbour, and the fishermen return with their nets. " +
	"Every evening the light changes slowly across the water, painting the boats in silver. " +
	"Children gather on the pier to watch, counting the stars as they appear one by one. " + `</p>
<p>` + "Later the tide comes in and the harbour fills again, lifting the boats from the sand. " +
	"The old lighthouse keeper writes in his journal about the weather and the passing ships. " +
	"<a href=\"/more\">Read more</a> about the harbour and its long history of quiet nights." + `</p>
<script>alert(1)</script></article></body></html>`

func TestExtract(t *testing.T) {
	code := `local a = ctx.html.extract(...)
		return { title = a.title, has_text = a.text:find("lighthouse keeper", 1, true) ~= nil,
			content = a.content }`
	result := sandbox.Run(t.Context(), "local html = [==["+article+"]==]\n"+
		strings.Replace(code, "...", `html, "https://example.test/notes/1"`, 1), &fakeHost{}, sandbox.DefaultLimits)
	if result.Err != nil {
		t.Fatal(result.Err)
	}

	value, _ := result.Value.(map[string]any)
	content, _ := value["content"].(string)
	if value["title"] != "Moon Notes" || value["has_text"] != true {
		t.Errorf("title/text = %v/%v", value["title"], value["has_text"])
	}

	if strings.Contains(content, "<script") || !strings.Contains(content, `href="https://example.test/more"`) {
		t.Errorf("content is not sanitized with absolute links: %s", content)
	}
}

func TestExtractFailures(t *testing.T) {
	cases := map[string]string{
		`ctx.html.extract("<p>x</p>", "/relative")`:     "base_url must be an absolute http or https URL",
		`ctx.html.extract("", "https://example.test/")`: "no readable content found",
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			result := sandbox.Run(t.Context(), `local a, err = `+call+` return { err = err }`, &fakeHost{}, sandbox.DefaultLimits)
			if result.Err != nil || !reflect.DeepEqual(result.Value, map[string]any{"err": want}) {
				t.Fatalf("Run = %+v, want err %q", result, want)
			}
		})
	}

	assertError(t, sandbox.Run(t.Context(), `ctx.html.extract("<p>x</p>") return {}`, &fakeHost{}, sandbox.DefaultLimits).Err,
		"2 arguments needed")
}
