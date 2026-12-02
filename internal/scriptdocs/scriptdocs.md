# Writing a Moonfeed script

Write a Lua 5.5 file that runs top to bottom once per run. `ctx` is the only Moonfeed-specific global. Define helpers with `local function` and use a top-level `return` to yield the complete feed. Saving checks syntax. Scheduled runs and trials also check the returned value. Lua 5.5 for-loop variables are read-only. Copy a loop variable to a local if you need to reassign it.

## Input from `ctx.feeds()`

The first call fetches the selected subscriptions live. Each call returns a fresh Lua table built from the same fetched data. Any fetch failure raises an error and fails the run. With no subscriptions, the result is an empty array.

Each element has `id` (subscription ID), `url` (subscription URL), `title`, `link`, `description`, and `items`. Each item has `id` (a fingerprint unique within that subscription), `title`, `link`, `description`, `content`, and `pub_date`. Channel and item text fields from upstream may be `nil`. `pub_date` is an integer in UTC milliseconds since the Unix epoch, or `nil` when missing or unparseable. RSS uses `<pubDate>` and Atom uses `<published>` with `<updated>` as a fallback. The first configured number of upstream items are considered and deduplicated in upstream order.

## Other `ctx` functions

- `ctx.hash(...)` returns lowercase hexadecimal SHA-256. Pass strings or `nil`. Arguments are framed so boundaries and `nil` values are preserved. Include both subscription ID and item ID when making a GUID across subscriptions.
- `ctx.now()` returns the current UTC time as integer Unix milliseconds.
- `ctx.log(...)` converts each argument with `tostring`, joins them with spaces, and records one log line. Logs appear in the trial result or the script's last run details. It returns no values.
- `ctx.cache(key, fn)` uses a per-script cache. `key` is a nonempty string of at most 1 KiB. Always pass a function as `fn`. On a hit it returns the value without calling `fn`, including when the value is `false`. On a miss it calls `fn` with no arguments. Errors propagate and `nil` is returned without storing it. The other supported values are UTF-8 strings, booleans, finite numbers, and acyclic tables of these with dense array indices or string keys. Cache values can contain at most 64 levels of tables. Unsupported values raise an error. A value that exceeds the cache's size or capacity limits is still returned.

Cache writes happen during a scheduled run. A successful run removes entries it did not use. Failed runs keep their writes and remove nothing. Saving new code retains the cache. Deleting the script removes it. A trial for an existing script can read its cache and memoize eligible misses for that trial only. Trials never write or mark entries or update the published feed.

Direct fetching, HTML extraction and selection, and LLM calls are not available yet.

## Return value

Return a table with exactly `title`, `link`, `description`, and `items`. The first three fields are strings. `items` is a dense array with keys `1` through its length. For an empty feed, set `items = {}` and still supply `title`, `link`, and `description`. Every item has exactly `guid`, `title`, `link`, `description`, and `pubDate`. The first four fields are strings. Strings must be valid UTF-8. Each `guid` must be nonempty, unique across the feed, and contain only XML-legal characters. `pubDate` is a required integer in UTC Unix milliseconds, with a UTC year from 1 through 9999. Input uses `pub_date` while output uses `pubDate`.

A missing return, missing or extra fields, incorrect types, or an invalid item fail the run. Errors identify the invalid field and item index when applicable. A successful scheduled run replaces the entire output, preserves the returned item order, and sanitizes HTML in descriptions. The previous output stays available if a run fails.

## Sandbox and limits

The sandbox includes `string` (excluding `string.dump`), `table`, `math`, `utf8`, and the base functions `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, and `rawset`. `pcall`, `xpcall`, metatable operations, `print`, coroutines, module loading, and dynamic code loading are unavailable. Scripts have no file, system command, or environment access.

Source is limited to 256 KiB. Each execution has a 500 million CPU step limit, 128 MiB of metered VM memory, and a configurable total deadline (10 minutes by default). Input has a configurable byte limit. The configured output byte limit applies to both the returned Lua value during conversion and the rendered XML. Log messages are capped at 1000 lines and 256 KiB, with a truncation marker added if another message would exceed either cap.

## Example

```lua
local items = {}
for _, feed in ipairs(ctx.feeds()) do
  for _, item in ipairs(feed.items) do
    items[#items + 1] = {
      guid = ctx.hash(feed.id, item.id),
      title = item.title or "",
      link = item.link or feed.link or "",
      description = item.content or item.description or "",
      pubDate = item.pub_date or ctx.now(),
    }
  end
end

return {
  title = "Combined subscriptions",
  link = "https://example.com/",
  description = "Recent items from all selected subscriptions",
  items = items,
}
```
