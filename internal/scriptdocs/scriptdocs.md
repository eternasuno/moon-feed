# Writing a Moonfeed script

Write a Lua 5.5 file that runs top to bottom once per run. `ctx` is the only Moonfeed-specific global. Define helpers with `local function` and use a top-level `return` to yield the complete feed. Saving checks syntax. Scheduled runs and trials also check the returned value. Lua 5.5 for-loop variables are read-only. Copy a loop variable to a local if you need to reassign it.

## Input from `ctx.feeds()`

The first call fetches the selected feeds live. Each call returns a fresh Lua table built from the same fetched feed data. Any fetch failure raises an error and fails the run. Feed fetches default to a 30-second timeout and cap each response body at 5 MiB. The decoded feed text has a byte budget equal to the script’s VM memory limit. Exceeding it fails the run with `feed data exceeds the memory limit`. With no feeds, the result is an empty array.

Each element has `id` (feed ID), `name` (the user-configured feed name, always a string), `url` (feed URL), `title` (the upstream channel `<title>`), `link`, `description`, and `items`. Each item has `id` (an ID unique across all feeds, derived from the feed ID and the item text; use it directly as `guid` and in cache keys), `title`, `link`, `description`, `content`, and `pub_date`. Channel and item text fields from upstream may be `nil`. `pub_date` is an integer in UTC milliseconds since the Unix epoch, or `nil` when missing or unparseable. RSS uses `<pubDate>` and Atom uses `<published>` with `<updated>` as a fallback. The first configured number of upstream items are considered and deduplicated in upstream order.

## Other `ctx` functions

- `ctx.hash(...)` returns lowercase hexadecimal SHA-256. Pass strings or `nil`. Arguments are framed so boundaries and `nil` values are preserved. Use it for keys built from long or arbitrary strings such as URLs; `item.id` needs no hashing.
- `ctx.now()` returns the current UTC time as integer Unix milliseconds.
- `ctx.log(...)` converts each argument with `tostring`, joins them with spaces, and records one log line. Logs appear in the trial result, the script's latest run, and its run history (the newest 50 scheduled runs). It returns no values.
- `ctx.cache(key, fn)` uses a per-script cache. `key` is a nonempty string of at most 1 KiB. Always pass a function as `fn`. On a hit it returns the value without calling `fn`, including when the value is `false`. If the stored size exceeds the current VM memory limit, a hit raises a Lua error before loading the value. On a miss it calls `fn` with no arguments. Errors propagate and `nil` is returned without storing it. The other supported values are UTF-8 strings, booleans, finite numbers, and acyclic tables of these with dense array indices or string keys. Cache values can contain at most 64 levels of tables. Unsupported values raise an error. The script’s total cache budget (`cache_mib`) defaults to 100 MiB. Cache value conversion uses the run’s VM memory limit as its budget. `ctx.cache` returns a value without storing it if it exceeds the conversion budget, would exceed the total cache budget, or is too large for SQLite to store. The scheduler continues.

Cache writes happen during a scheduled run. A successful run removes entries it did not use. Failed runs keep their writes and remove nothing. Saving new code retains the cache. Deleting the script removes it. A trial for an existing script can read its cache and memoize eligible misses for that trial only. Trials never write or mark entries or update the published feed.

## Web pages

These functions return `nil, err` (a string) for ordinary failures such as network errors, blocked addresses, timeouts, oversized responses or unparseable input; check the second value. Wrong argument types or invalid options raise an error.

- `ctx.fetch(url, opts?)` directly requests an absolute `http` or `https` URL and returns `{status, headers, body, url}`. `status` is an integer; non-2xx responses are returned normally. `headers` maps lowercase names to values, with repeated headers joined by `, `. `url` is the final URL after at most 5 redirects. Textual bodies (`text/*`, JSON, XML, JavaScript) are converted to UTF-8 from the declared or detected encoding, such as Shift_JIS, EUC-JP or GBK; other bodies are returned as raw bytes. Options: `method` (`"GET"`, `"POST"` or `"HEAD"`; default `"GET"`), `headers` (string keys and values; the configured User-Agent is sent unless you set one), `body` (string), and `timeout` (1–3600 seconds, fractions allowed; default 30 seconds, always bounded by the run deadline). Private, loopback and link-local addresses are rejected, including after redirects. Each response body is capped at 5 MiB.
- `ctx.browserless.unblock(url, opts?)` renders an absolute `http` or `https` URL through the configured Browserless service and returns the page HTML as a string, or `nil, err` on ordinary failure. The options are `timeout` (1–3600 seconds, fractions allowed; default 30 seconds, bounded by the run deadline) and `proxy` (`"residential"` or `"datacenter"`, with no proxy when omitted). Unknown options and wrong types raise an error. The error string is `browserless not configured` without an endpoint, `browserless returned HTTP <n>` for a non-2xx response, `browserless returned an invalid response` for invalid JSON, or `browserless returned no content` for missing or null content. The response body is capped at 5 MiB, and the HTML counts against VM memory. The function forwards no request headers and returns only the HTML on success. Browser rendering is slower. Use it only for pages that need it.
- `ctx.extract(html, base_url)` finds the main article with Readability, without making requests, and returns `{title, byline, content, text}`. `content` is sanitized HTML with links and images resolved against `base_url`; `text` is plain text. `title` and `byline` are `nil` when not found. It returns `nil, "no readable content found"` for pages without an article and `nil, "html too large"` for inputs over 5 MiB.
- `ctx.html.select(html, css, prop?, opts?)` returns an array of strings, one per matching element in document order. No matches return an empty array. Omit `prop` or pass `nil` for `outerHTML` (re-serialized HTML that may differ from the source). Use the case-sensitive `"textContent"` to get all descendant text in order, including script and style text, with whitespace kept and entities decoded according to HTML parsing rules. Comments and HTML `template` content are excluded. Any other string reads that attribute, or `""` if missing. Use `[attr]` to require an ordinary HTML attribute. When reading properties, HTML attribute names are case-insensitive, SVG and MathML attribute names match exactly, and names such as `xlink:href` match namespaced attributes. Cascadia lowercases selector attribute names and compares only the local key, so `[viewBox]` misses SVG `viewBox`, and `use[href]` matches `xlink:href` even though reading `"href"` returns `""`.
- Use the default document mode for whole pages. Standalone table tags (`tr`, `td`, `th`, `tbody`, `thead`, `tfoot`, `caption`, `col`, `colgroup`) are dropped outside a table. Pass `{ fragment = true }` to parse in a template context when re-querying a row or cell's `outerHTML`. Fragment mode preserves those table tags when the first element of the fragment is a table element; whitespace, comments or text may precede it and other elements may follow it. The first element decides the parsing mode, so an ordinary element first, as in `<div></div><tr><td>A</td></tr>`, drops the row and cell tags; wrap such markup in `<table>` and use the default mode instead. Fragment mode drops `html`, `head`, and `body` wrappers.
- Inputs over 5 MiB return `nil, "html too large"`. An invalid selector returns `nil, "invalid selector: ..."`. Results count against VM memory as they are produced, and nested matches can produce more output than the input.

Cascadia v1.3.5 supports universal, type, class, ID and attribute selectors (`[attr]`, `=`, `~=`, `|=`, `^=`, `$=`, `*=`), descendant and `>`, `+`, `~` combinators, and selector lists. It supports `:nth-child()`, `:nth-last-child()`, `:nth-of-type()`, `:nth-last-of-type()`, `:first-child`, `:last-child`, `:first-of-type`, `:last-of-type`, `:only-child`, `:only-of-type`, `:empty`, `:root`, `:not()`, `:has()`, `:lang()`, `:link`, `:enabled`, `:disabled`, and `:checked`.

Cascadia extensions include `:input`, `:contains()`, `:containsown()`, `:matches()`, `:matchesown()`, `:haschild()`, and the attribute operators `!=` and `#=`. Regex arguments are written directly, as in `p:matches(^A)` and `[href#=(\.pdf$)]`. The selectors `:visited`, `:hover`, `:active`, `:focus`, and `:target` parse and never match.

Rejected selectors include `:is()`, `:where()`, `:any-link`, `:scope`, `:dir()`, `:placeholder-shown`, and pseudo-elements such as `::before`. An invalid member makes the entire selector list invalid. The traversal can match elements inside HTML `template` elements.

```lua
for _, item in ipairs(ctx.html.select(html, "ul.list li")) do
  local title = ctx.html.select(item, "a", "textContent")[1]
  local link  = ctx.html.select(item, "a", "href")[1]
end

for _, row in ipairs(ctx.html.select(html, "table.list tr")) do
  local title = ctx.html.select(row, "td:nth-child(1)", "textContent", { fragment = true })[1]
  local link  = ctx.html.select(row, "td:nth-child(2) a", "href", { fragment = true })[1]
end
```

For whole-page text, use `ctx.html.select(html, "body", "textContent")[1]`.

Cache fetched pages with `ctx.cache` so each item is fetched once instead of on every run:

```lua
local function full_text(link)
  return ctx.cache(ctx.hash("article", link), function()
    local page, err = ctx.fetch(link)
    if not page then ctx.log("fetch failed", link, err) return nil end
    if page.status ~= 200 then return nil end
    local article = ctx.extract(page.body, page.url)
    return article and article.content
  end)
end
```

A `nil` result is not cached, so a failed fetch is retried in the next run.

## JSON

- `ctx.json.decode(text)` parses one JSON value. Objects become string-keyed tables and arrays become arrays; integers stay integers (beyond 64-bit range they become floats). `null` becomes `nil`, so an object field set to `null` is absent. `null` elements are dropped from arrays, so `[1, null, 2]` decodes to `{1, 2}`; arrays never have holes, but positions after a `null` shift down. It returns `nil, "invalid JSON: ..."` for malformed input, trailing data or nesting deeper than 64, and `nil, "json too large"` for inputs over 5 MiB. Results count against VM memory.
- `ctx.json.encode(value)` returns a JSON string. It accepts strings (valid UTF-8), booleans, finite numbers, `nil` (`null`) and tables that are dense arrays or string-keyed maps, without cycles and nested at most 64 deep. Object keys are sorted, an empty table encodes as `[]`, and floats keep a fractional part (`2.0`). Other values raise an error naming the offending path.

```lua
local res, err = ctx.fetch("https://api.example.com/posts", {
  method = "POST",
  headers = {["content-type"] = "application/json"},
  body = ctx.json.encode({limit = 20}),
})
if not res then error(err) end
local data = assert(ctx.json.decode(res.body))
for _, post in ipairs(data.posts) do
  ctx.log(post.id, post.title)
end
```

## Time strings

`ctx.time.parse(text, layout, opts?)` parses a time string and returns integer UTC milliseconds, ready for `pubDate`. `layout` uses Go's reference time `Mon Jan 2 15:04:05 MST 2006` rather than `%Y`-style directives: write how that exact moment would look in your format, for example `"2006-01-02 15:04:05"` for `2026-12-08 16:23:43`. Common parts are `2006` (year), `01` (month), `02` (day), `15` (24-hour), `04` (minute), `05` (second), `Jan` (month name), `Mon` (weekday name), and `.000` (fixed fractional seconds). `01` and `02` require two digits; use `1` and `2` for months and days written without a leading zero, as in `2026-1-8`. Fractional seconds after `05` are also accepted when the layout omits them.

- `opts.tz` names the IANA time zone, such as `"Asia/Shanghai"`, used when the text has no offset. The default is UTC.
- An offset in the text wins over `tz`: write `-07:00`, `-0700` or `-07` in the layout to read `+08:00`, `+0800` or `+08`, and `Z07:00` to also accept `Z` for UTC.
- `tz` must be a canonical IANA name such as `"Asia/Shanghai"` or `"Etc/GMT-8"` (at most 64 bytes); `"Local"`, `"localtime"` and file paths are rejected.
- Zone abbreviations (`MST` in the layout) are unreliable: only `UTC`, `GMT` and abbreviations defined in `tz` get their real offset. An abbreviation that parses but is not defined in `tz` is read as UTC without an error. For example `CST` means UTC+0 without `tz`, +8 with `"Asia/Shanghai"` and -6 with `"America/Chicago"`. Pass a matching `tz` whenever the text carries an abbreviation.
- Text that does not match the layout, values Go's parser rejects such as February 30, and text over 256 bytes return `nil, "invalid time: ..."`. Wrong argument types, unknown options, invalid or unknown zone names, and layouts over 256 bytes raise an error.

```lua
local ms = assert(ctx.time.parse(post.created_at, "2006-01-02 15:04:05", {tz = "Asia/Shanghai"}))
local iso = assert(ctx.time.parse("2026-12-08T08:23:43Z", "2006-01-02T15:04:05Z07:00"))
```

## Language model

`ctx.llm(prompt, opts?)` sends `prompt` as the user message to the configured OpenAI-compatible chat API using the model from settings and returns the reply text. The only options are `system` (string system message) and `json` (boolean). With `json = true` the API is asked for a JSON object and the reply is parsed into a Lua table (a surrounding Markdown code fence is removed first) with the same rules as `ctx.json.decode`. Ordinary failures return `nil, err`: `"llm not configured"`, `"daily token limit exceeded"`, HTTP or network errors, timeouts, and replies that are not valid JSON when `json = true`. Wrong argument types or unknown options raise an error. If `prompt` and `system` together exceed 16 MiB, the function returns `nil, "llm request too large"` before dispatch. LLM replies are limited to 8 MiB.

All scripts and trial runs share one daily token limit that resets at 00:00 UTC. A limit of zero disables the quota. Moonfeed logs every dispatched call, including failed calls and calls made during trials, and retains the records for 30 days. The daily total sums the prompt and completion tokens reported for those calls. Calls without usage data add zero tokens. Calls already in flight finish, so a day can slightly exceed the limit. Wrap calls in `ctx.cache` so each item is processed once:

```lua
local summary = ctx.cache("summary:" .. item.id, function()
  local text, err = ctx.llm("Summarize in two sentences:\n" .. (item.content or item.description or ""),
    {system = "You write concise English summaries."})
  if not text then ctx.log("llm failed", err) end
  return text
end)
```

## Return value

Return a table with exactly `title`, `link`, `description`, and `items`. The first three fields are strings. `items` is a dense array with keys `1` through its length. For an empty feed, set `items = {}` and still supply `title`, `link`, and `description`. Every item has exactly `guid`, `title`, `link`, `description`, and `pubDate`. The first four fields are strings. Strings must be valid UTF-8. Each `guid` must be nonempty, unique across the feed, and contain only XML-legal characters. `pubDate` is a required integer in UTC Unix milliseconds, with a UTC year from 1 through 9999. Input uses `pub_date` while output uses `pubDate`.

A missing return, missing or extra fields, incorrect types, or an invalid item fail the run. Errors identify the invalid field and item index when applicable. A successful scheduled run replaces the entire output, preserves the returned item order, and sanitizes HTML in descriptions. Return value conversion uses the script’s VM memory limit as its budget. If SQLite cannot store the rendered RSS because of its size, the run fails with `rendered RSS is too large to store` and the scheduler continues. The previous output stays available if a run fails.

## Sandbox and limits

The sandbox includes `string` (excluding `string.dump`), `table`, `math`, `utf8`, and the base functions `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, and `rawset`. `pcall`, `xpcall`, metatable operations, `print`, coroutines, module loading, and dynamic code loading are unavailable. Scripts have no file, system command, or environment access.

Source is limited to 256 KiB. Each scheduled run and trial uses its own worker process. The total timeout (`timeout_sec`) and metered VM memory (`memory_mib`) default to 600 seconds and 128 MiB. Trials use the draft’s timeout and memory options or the global defaults. The worker is stopped at the deadline and the run fails with `run deadline exceeded`. A VM quota failure or worker memory watchdog exit is reported as `memory limit exceeded`. Log messages stream to the service with caps of 1000 lines and 256 KiB and a truncation marker if another message would exceed either cap.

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
      pubDate = item.pub_date or ctx.now(),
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
