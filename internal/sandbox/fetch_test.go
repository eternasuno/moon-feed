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
		local r = ctx.fetch("https://example.test/a", {
			method = "post", headers = { ["X-Key"] = "k" }, body = "q=1", timeout = 1.5, browser = true,
		})
		ctx.fetch("https://example.test/b")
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
			Body: "q=1", Timeout: 1500 * time.Millisecond, Browser: true,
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
	code := `local r, err = ctx.fetch("https://example.test/") return { missing = r == nil, err = err }`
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
		`ctx.fetch()`:                           "bad argument",
		`ctx.fetch(1)`:                          "url must be a string",
		`ctx.fetch("u", "opts")`:                "options must be a table",
		`ctx.fetch("u", { method = "PUT" })`:    "method must be GET, POST or HEAD",
		`ctx.fetch("u", { timeout = 0 })`:       `invalid option "timeout"`,
		`ctx.fetch("u", { timeout = "5" })`:     `invalid option "timeout"`,
		`ctx.fetch("u", { headers = { 1 } })`:   `invalid option "headers"`,
		`ctx.fetch("u", { browser = "yes" })`:   `invalid option "browser"`,
		`ctx.fetch("u", { retries = 2 })`:       `unknown option "retries"`,
		`ctx.fetch("u", { [1] = "positional"})`: `unknown option ""`,
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", host, sandbox.DefaultLimits).Err, want)
		})
	}
}

func TestFetchDeadlineFailsRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	host := &fakeHost{fetch: func(context.Context, model.FetchRequest) (model.FetchResponse, error) {
		cancel()

		return model.FetchResponse{}, context.Canceled
	}}
	code := `local r, err = ctx.fetch("https://example.test/") return { err = err }`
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
	code := `local a = ctx.extract(...)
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
		`ctx.extract("<p>x</p>", "/relative")`:     "base_url must be an absolute http or https URL",
		`ctx.extract("", "https://example.test/")`: "no readable content found",
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			result := sandbox.Run(t.Context(), `local a, err = `+call+` return { err = err }`, &fakeHost{}, sandbox.DefaultLimits)
			if result.Err != nil || !reflect.DeepEqual(result.Value, map[string]any{"err": want}) {
				t.Fatalf("Run = %+v, want err %q", result, want)
			}
		})
	}

	assertError(t, sandbox.Run(t.Context(), `ctx.extract("<p>x</p>") return {}`, &fakeHost{}, sandbox.DefaultLimits).Err,
		"2 arguments needed")
}

func TestHTMLXPath(t *testing.T) {
	code := `
		local html = [[<ul><li class="a" data-id="1">One <b>1</b></li><li class="a">Two</li></ul>]]
		return {
			elements = ctx.html.xpath(html, "//li[@class='a']"),
			attrs = ctx.html.xpath(html, "//li/@data-id"),
			texts = ctx.html.xpath(html, "//li/text()"),
			string = ctx.html.xpath(html, "string(//li)"),
			ratio = ctx.html.xpath(html, "count(//li) div 4"),
			exists = ctx.html.xpath(html, "boolean(//b)"),
			none = ctx.html.xpath(html, "//p"),
		}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{
		"elements": []any{`<li class="a" data-id="1">One <b>1</b></li>`, `<li class="a">Two</li>`},
		"attrs":    []any{"1"},
		"texts":    []any{"One ", "Two"},
		"string":   []any{"One 1"},
		"ratio":    []any{"0.5"},
		"exists":   []any{"true"},
		"none":     []any{},
	}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestHTMLXPathNestedMatchesExceedMemory(t *testing.T) {
	lim := sandbox.DefaultLimits
	lim.Memory = 64 << 10
	code := `
		local html = string.rep("<div>", 300) .. string.rep("x", 4096) .. string.rep("</div>", 300)
		return { count = #ctx.html.xpath(html, "//div") }
	`
	assertError(t, sandbox.Run(t.Context(), code, &fakeHost{}, lim).Err, "memory limit exceeded")
}

func TestHTMLXPathStopsOnDeadline(t *testing.T) {
	ctx := &expiringSelectContext{Context: t.Context(), remaining: 20}
	code := `
		local elements = ctx.html.xpath(string.rep("<i>match</i>", 1001), "//i")
		return { count = #elements }
	`
	result := sandbox.Run(ctx, code, &fakeHost{}, sandbox.DefaultLimits)
	assertError(t, result.Err, "run deadline exceeded")
	if !errors.Is(result.Err, context.DeadlineExceeded) {
		t.Fatalf("Run error = %v, want context deadline exceeded", result.Err)
	}
}

// Expire after execution starts and before evaluation has visited every match.
type expiringSelectContext struct {
	context.Context
	remaining int
}

func (ctx *expiringSelectContext) Err() error {
	if ctx.remaining == 0 {
		return context.DeadlineExceeded
	}

	ctx.remaining--

	return nil
}

func TestHTMLXPathAllMatchesAndInvalidExpression(t *testing.T) {
	code := `
		local many = ctx.html.xpath(string.rep("<i></i>", 1001), "//i")
		local none, err = ctx.html.xpath("<p></p>", "//p[")
		return { count = #many, missing = none == nil, err = err }`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	value, _ := result.Value.(map[string]any)
	if result.Err != nil || value["count"] != int64(1001) || value["missing"] != true ||
		!strings.HasPrefix(value["err"].(string), "invalid xpath") {
		t.Fatalf("Run = %+v", result)
	}
}
