# Writing a Moonfeed script

A script is a Lua 5.5 file that runs top to bottom once per run and ends with a top-level `return` of the complete feed. `ctx` is the only Moonfeed global. Define helpers with `local function`. Lua 5.5 for-loop variables are read-only, so copy one to a local before reassigning it. Errors fail the run and report the Lua error and line.

Conventions: functions that touch the network or parse input return `nil, err` (a string) on ordinary failure, so check the second value. Wrong argument types and unknown options raise an error. Large results count against the VM memory limit.

Functions are grouped by domain:

- Run: `ctx.feeds`, `ctx.log`, `ctx.hash`, `ctx.sleep`, `ctx.cache`
- `ctx.http`: network requests (`fetch`, `unblock`)
- `ctx.html`: parsing HTML you already have, without requests (`extract`, `select`)
- `ctx.json`: `decode`, `encode`
- `ctx.time`: `now`, `parse`
- `ctx.llm`: the configured language model (`generate`) and decision model (`decide`)

## Input: `ctx.feeds()`

Returns an array with one element per selected feed (empty when there are none). The feeds are fetched live on the first call, and any fetch failure fails the run.

- Feed: `id`, `name` (the configured name, always a string), `url`, `title`, `link`, `description`, `items`.
- Item: `id`, `title`, `link`, `description`, `content`, `pub_date`. `id` is unique across all feeds; use it directly as `guid` and in cache keys. `pub_date` is integer UTC milliseconds.
- Upstream text fields and `pub_date` may be `nil`. Items keep upstream order, limited to the feed's configured maximum.

## Run utilities: `ctx.log`, `ctx.hash`, `ctx.sleep`

- `ctx.log(...)` joins its arguments with `tostring` and spaces into one log line, shown in trial results and run history.
- `ctx.hash(...)` returns the lowercase hex SHA-256 of its string or `nil` arguments, with argument boundaries preserved. Use it for cache keys built from URLs or other long strings.
- `ctx.sleep(seconds)` waits 0–60 seconds (fractions allowed) to pace requests to rate-limited sites. The wait counts toward the run timeout. A wait that would pass the run deadline raises `ctx.sleep: exceeds the run deadline` immediately. Non-numbers (including numeric strings), NaN and out-of-range values raise an error.

## Cache: `ctx.cache(key, fn)`

A per-script store. `key` is a nonempty string of at most 1 KiB, usually a purpose prefix plus `item.id`, or `ctx.hash(...)`. On a hit it returns the stored value (including `false`) without calling `fn`. On a miss it calls `fn()`, stores the result and returns it. Errors in `fn` propagate and `nil` is never stored, so a failure is retried next run.

Storable values are UTF-8 strings, booleans, finite numbers, and tables of these (dense arrays or string-keyed maps, no cycles, at most 64 levels). Other values raise an error. A value too large for the script's cache budget (`cache_mib`, default 100 MiB) is returned without being stored.

A successful scheduled run deletes the entries it did not read or write; a failed run deletes nothing. Trials read the cache but keep misses in memory only. Saving new code keeps the cache.

## Network requests: `ctx.http`

- `ctx.http.fetch(url, opts?)` requests an absolute `http(s)` URL and returns `{status, headers, body, url}`. Non-2xx responses are returned normally. `headers` has lowercase names, with repeated headers joined by `, `. `url` is the final URL after at most 5 redirects. Text bodies (`text/*`, JSON, XML, JavaScript) are converted to UTF-8 from encodings such as Shift_JIS, EUC-JP or GBK; other bodies are raw bytes. Options: `method` (`"GET"`, `"POST"` or `"HEAD"`), `headers` (the configured User-Agent is sent unless you set one), `body` (string), `timeout` (1–3600 seconds, default 30). Private and loopback addresses are rejected and bodies are capped at 5 MiB.
- `ctx.http.unblock(url, opts?)` renders the page in the configured Browserless service and returns its HTML. Options are `timeout` (1–3600 seconds, default 30), `proxy` (`"residential"` or `"datacenter"`), `navigation`, `wait_selector`, and `best_attempt`. For example, `wait_selector = { selector = "#content", visible = true, timeout = 20 }` waits for a visible match. The table requires a nonempty CSS `selector` string. Both `visible` (boolean) and `timeout` (1–3600 seconds, fractions allowed) are optional. Browserless defaults apply to omitted wait fields. With `best_attempt = true` (default `false`), Browserless returns the page as-is if the wait fails or times out. Keep `wait_selector.timeout` well below the request timeout when using `best_attempt` so the response has time to arrive. Moonfeed does not enforce this recommendation. `timeout = 90, navigation = { wait_until = "domcontentloaded", timeout = 60 }` tunes page navigation: `wait_until` is `"load"`, `"domcontentloaded"`, `"networkidle0"` or `"networkidle2"`, and `timeout` (1–3600 seconds, fractions allowed) is the navigation timeout. Both fields are optional and Browserless defaults apply to omitted ones (its navigation timeout is typically 30 seconds, independent of the request `timeout`); the request `timeout` and the run deadline still bound the whole call, so keep `navigation.timeout` below them. `"domcontentloaded"` combined with `wait_selector` avoids waiting for ads and images. Errors include `browserless not configured`. Rendering is slow, so use it only for pages that `ctx.http.fetch` cannot read.

## HTML parsing: `ctx.html`

These functions parse a string and never make requests; pass them the body returned by `ctx.http.fetch` or `ctx.http.unblock`.

- `ctx.html.extract(html, base_url)` finds the main article with Readability and returns `{title, byline, content, text}`. `content` is sanitized HTML with links resolved against `base_url`; `text` is plain text; `title` and `byline` may be `nil`. Returns `nil, "no readable content found"` when there is no article.
- `ctx.html.select(html, css, prop?, opts?)` returns an array of strings, one per match in document order (empty for no matches). Omit `prop` for the outer HTML, pass `"textContent"` for all descendant text, or name an attribute (`""` when missing). Re-querying a table row or cell's HTML needs `{ fragment = true }`, because standalone `tr`/`td`/`th` tags are otherwise dropped. An invalid selector returns `nil, "invalid selector: ..."`.

HTML inputs over 5 MiB return `nil, "html too large"`.

Selectors use Cascadia: standard type, class, ID and attribute selectors, all combinators, selector lists, `:nth-child()` and related pseudo-classes, `:first-child`, `:last-child`, `:only-child`, `:empty`, `:root`, `:not()`, `:has()`, plus the extensions `:contains()`, `:containsown()`, `:matches(regex)` and `[attr#=(regex)]`. `:is()`, `:where()`, `:scope` and pseudo-elements such as `::before` are invalid. Attribute selectors match lowercased names, so `[viewBox]` does not match SVG.

```lua
for _, li in ipairs(ctx.html.select(html, "ul.list li")) do
  local title = ctx.html.select(li, "a", "textContent")[1]
  local link  = ctx.html.select(li, "a", "href")[1]
end

for _, row in ipairs(ctx.html.select(html, "table.list tr")) do
  local title = ctx.html.select(row, "td:nth-child(1)", "textContent", { fragment = true })[1]
end
```

Combine `ctx.http`, `ctx.html` and `ctx.cache` so each page is fetched only once:

```lua
local function full_text(link)
  return ctx.cache(ctx.hash("article", link), function()
    local page, err = ctx.http.fetch(link)
    if not page then ctx.log("fetch failed", link, err) return nil end
    if page.status ~= 200 then return nil end
    local article = ctx.html.extract(page.body, page.url)
    return article and article.content
  end)
end
```

## JSON: `ctx.json`

- `ctx.json.decode(text)` parses one JSON value into Lua. Integers stay integers. `null` becomes `nil`: object fields set to `null` are absent and `null` array elements are dropped, so later elements shift down. Returns `nil, "invalid JSON: ..."` for malformed input or nesting deeper than 64, and `nil, "json too large"` over 5 MiB.
- `ctx.json.encode(value)` returns a JSON string from strings, booleans, finite numbers, `nil` and tables that are dense arrays or string-keyed maps (no cycles, at most 64 levels). Keys are sorted, `{}` encodes as `[]`, and floats keep a fraction (`2.0`). Other values raise an error.

```lua
local res, err = ctx.http.fetch("https://api.example.com/posts", {
  method = "POST",
  headers = {["content-type"] = "application/json"},
  body = ctx.json.encode({limit = 20}),
})
if not res then error(err) end
local data = assert(ctx.json.decode(res.body))
```

## Time: `ctx.time`

`ctx.time.now()` returns the current UTC time in integer milliseconds.

`ctx.time.parse(text, layout, opts?)` returns integer UTC milliseconds, ready for `pubDate`. `layout` is Go's reference time `Mon Jan 2 15:04:05 MST 2006` written in your format, not `%Y` directives: `2006` year, `01` month, `02` day, `15` hour (24h), `04` minute, `05` second, `Jan` month name, `Mon` weekday, `.000` fractional seconds. Use `1` and `2` for months and days without a leading zero.

- `opts.tz` is a canonical IANA zone such as `"Asia/Shanghai"`, used when the text has no offset (default UTC). `"Local"` and paths are rejected.
- A numeric offset in the text wins over `tz`. Write `-07:00`, `-0700` or `-07` in the layout, or `Z07:00` to also accept `Z`.
- Avoid relying on zone abbreviations (`MST`): an abbreviation not defined in `tz` silently becomes UTC. Pass a matching `tz` when the text has one.
- Text that does not match, impossible dates and text over 256 bytes return `nil, "invalid time: ..."`.

```lua
local ms  = assert(ctx.time.parse(post.created_at, "2006-01-02 15:04:05", {tz = "Asia/Shanghai"}))
local iso = assert(ctx.time.parse("2026-12-08T08:23:43Z", "2006-01-02T15:04:05Z07:00"))
```

## Language model: `ctx.llm`

`ctx.llm.generate(prompt, opts?)` sends `prompt` to the configured OpenAI-compatible chat model and returns the reply text. Options: `system` (system message) and `json` (when `true`, requests a JSON object and returns it decoded like `ctx.json.decode`). Ordinary failures return `nil, err`, for example `"llm not configured"`, `"daily token limit exceeded"`, network errors, or invalid JSON with `json = true`.

All scripts and trials share one daily token limit that resets at 00:00 UTC, so wrap calls in `ctx.cache`:

```lua
local summary = ctx.cache("summary:" .. item.id, function()
  local text, err = ctx.llm.generate("Summarize in two sentences:\n" .. (item.content or item.description or ""),
    {system = "You write concise English summaries."})
  if not text then ctx.log("llm failed", err) end
  return text
end)
```

`ctx.llm.decide(state, questions, opts?)` asks the configured decision model (System One API) typed questions about `state` and returns a table of answers keyed by question name. `state` is a string or a table (encoded as JSON). `questions` is a non-empty table mapping each non-empty name to a non-empty question table:

- `{type = "noul", instructions = "..."}`: yes/no; the answer's `noul` is the probability of yes (0 to 1). Optional `criteria = {["true"] = "...", ["false"] = "..."}`.
- `{type = "choice", instructions = "...", criteria = {name = "description", ...}}`: the answer has `choice` (most likely name), `probabilities` (per name) and `confidence`.
- `{type = "score", instructions = "...", criteria = {"lowest", ..., "highest"}}`: the answer has `score` (expected level from 0), `probabilities` and `legend` keyed by `"0"`, `"1"`, ... and `confidence`.

The only option is `model`, overriding the configured model. Questions are passed to the API unchecked; ordinary failures return `nil, err`, for example `"decision not configured"`, `"daily token limit exceeded"`, `"decision request too large"` or `"decision returned HTTP 400: ..."`. Answers are probabilities: the script chooses its own thresholds (re-check them after changing the model). The model answers the question literally, so describe both sides in `criteria`; for example, if product-launch promotions count as ads, say so in the `true` description and keep them out of the `false` one. Calls share the LLM timeout and daily token limit.

```lua
local answers, err = ctx.llm.decide(
  {title = item.title, summary = item.description},
  {
    ad = {type = "noul", instructions = "Is this an advertisement or sponsored content?"},
    topic = {type = "choice", instructions = "What is the main topic?",
      criteria = {tech = "Technology", business = "Business", other = "Anything else"}},
    quality = {type = "score", instructions = "How informative is this item?",
      criteria = {"Low", "Medium", "High"}},
  }
)
if not answers then ctx.log("decide failed", err) end
-- answers.ad.noul, answers.topic.choice, answers.quality.score
```

## Return value

Return a table with exactly `title`, `link`, `description` (strings) and `items` (a dense array, `{}` when empty). Each item has exactly `guid`, `title`, `link`, `description` (strings) and `pubDate` (integer UTC milliseconds, required). Note the input uses `pub_date` and the output `pubDate`. Strings must be valid UTF-8, and each `guid` must be nonempty and unique.

Missing or extra fields and wrong types fail the run with an error naming the field and item index. A successful run replaces the whole feed in the returned order, with HTML in descriptions sanitized; a failed run keeps the previous feed.

## Sandbox and limits

Available: `string` (without `string.dump`), `table`, `math`, `utf8`, `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, `rawset`. Not available: `pcall`, `xpcall`, metatables, `print`, coroutines, `require`, `load`, files, `os` and `io`.

Source is limited to 256 KiB. A run's timeout (`timeout_sec`, default 600 seconds) and VM memory (`memory_mib`, default 128 MiB) are set per script; exceeding them fails the run with `run deadline exceeded` or `memory limit exceeded`. Logs are capped at 1000 lines and 256 KiB.

## Example

```lua
local items = {}
for _, feed in ipairs(ctx.feeds()) do
  for _, item in ipairs(feed.items) do
    items[#items + 1] = {
      guid = item.id,
      title = item.title or "",
      link = item.link or feed.link or "",
      description = item.content or item.description or "",
      pubDate = item.pub_date or ctx.time.now(),
    }
  end
end

return {
  title = "Combined feeds",
  link = "https://example.com/",
  description = "Recent items from all selected feeds",
  items = items,
}
```
