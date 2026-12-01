package sandbox_test

import (
	"testing"

	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestRunAllowedEnvironment(t *testing.T) {
	code := `
local allowed = {
  string = true, table = true, math = true, utf8 = true,
  assert = true, error = true, ipairs = true, pairs = true, next = true,
  select = true, tonumber = true, tostring = true, type = true,
  rawequal = true, rawlen = true, rawget = true, rawset = true,
  process = true,
}
assert(ctx == nil)
assert(string.dump == nil and ("").dump == nil)
for name in pairs(allowed) do
  if name ~= "process" then assert(_ENV[name] ~= nil, name) end
end
for name in pairs(_ENV) do assert(allowed[name], name) end
function process(item, ctx) return item end
`
	input := testItem()
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: code})
	requireResult(t, got, sandbox.Result{Status: item.StatusProcessed, Output: input})
}

func TestRunMissingCategoriesAreAnEmptySequence(t *testing.T) {
	input := item.Item{Title: "Upstream"}
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	code := `function process(item, ctx)
  assert(type(item.categories) == "table" and #item.categories == 0)
  return item
end`
	got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: code})
	want := item.Item{Title: input.Title, Categories: []string{}}
	requireResult(t, got, sandbox.Result{Status: item.StatusProcessed, Output: want})
}

func TestRunFeedInfo(t *testing.T) {
	input := testItem()
	feed := sandbox.FeedInfo{Name: "My feed", URL: "https://example.com/feed", Title: "Channel", Link: "https://example.com/"}
	code := `function process(item, ctx)
  local feed = ctx.feed
  assert(feed.name == "My feed")
  assert(feed.title == "Channel")
  assert(feed.link == "https://example.com/")
  ctx.log(feed.url)
  feed.name = "changed"
  feed.url = "changed"
  return item
end`
	runner := sandbox.Runner{Limits: sandbox.DefaultLimits}
	for _, url := range []string{feed.URL, ""} {
		feed.URL = url
		wantURL := url
		if url == "" {
			wantURL = "nil"
		}

		for range 2 {
			got := runner.Run(t.Context(), sandbox.Request{Item: input, Code: code, Feed: feed})
			requireResult(t, got, sandbox.Result{Status: item.StatusProcessed, Output: input, Logs: []string{wantURL}})
		}
	}
}

func TestRunLogLimits(t *testing.T) {
	input := testItem()
	code := `function process(item, ctx)
  ctx.log("entry", 7, true, nil)
  ctx.log("second")
  ctx.log("third")
  error("failed")
end`
	cases := []struct {
		name  string
		lines int
		bytes int
		want  []string
	}{
		{"all", 3, 27, []string{"entry 7 true nil", "second", "third"}},
		{"lines", 1, 100, []string{"entry 7 true nil", "log truncated"}},
		{"bytes", 10, 16, []string{"entry 7 true nil", "log truncated"}},
		{"first line too large", 10, 15, []string{"log truncated"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limits := sandbox.DefaultLimits
			limits.LogLines, limits.LogBytes = tc.lines, tc.bytes
			got := (sandbox.Runner{Limits: limits}).Run(t.Context(), sandbox.Request{Item: input, Code: code})
			want := sandbox.Result{Status: item.StatusFailed, Output: input, Error: "script:5: failed", Logs: tc.want}
			requireResult(t, got, want)
		})
	}
}
