# Moonfeed process script reference

You are writing a Lua 5.5 script for Moonfeed, an RSS post-processing service. The script runs once per upstream feed item and returns the item to publish in the output RSS.

## Entry point

Define a global function `process(item, ctx)`:

```lua
function process(item, ctx)
  -- change item fields here
  return item
end
```

The top level of the script runs before every call, without `ctx`; keep it to function and constant definitions.

## Three ways to finish

| Script ending | Result | Effect |
| --- | --- | --- |
| `return item` (or any valid item table) | processed | Published in the output RSS |
| `return nil` | filtered | Not published, and not processed again |
| `error("reason")`, a runtime error, a resource limit or an invalid return value | failed | The original item is published with the error prepended to its description; it is processed again after the next successful fetch of the feed |

Call `error("reason")` when the item should be retried later. There is no `pcall`: any error ends the run.

## Item fields

All fields are writable. Missing fields in the returned table count as empty.

| Field | Type | Meaning |
| --- | --- | --- |
| `title` | string | Item title |
| `link` | string | Absolute http(s) URL or empty |
| `description` | string | Summary (HTML allowed) |
| `content` | string | Full content as HTML |
| `author` | string | Author name |
| `categories` | sequence of strings | Categories, for example `{ "news", "tech" }` |
| `pubDate` | string | RFC 3339 time such as `2026-12-01T08:00:00Z`, or empty; pre-filled with the upstream publication time |

Rules for the returned table:

- Only the fields above are allowed; any other key makes the result fail.
- String fields must be strings; `categories` must be a sequence of strings.
- `title` and `description` must not both be empty.
- `pubDate` must be RFC 3339 or empty. Empty means "use the time Moonfeed stored the result".
- Limits: title 1000 characters, description 64 KiB, content 2 MiB, author 200 characters, at most 50 categories of 100 characters.
- HTML in `description` and `content` is sanitized before publishing (scripts, styles, classes and event attributes are removed).

## ctx

| Name | Type | Meaning |
| --- | --- | --- |
| `ctx.log(...)` | function | Writes a log line; arguments are converted with `tostring` and joined with spaces. Shown in trial runs |
| `ctx.feed` | table (read-only copy) | `name` (feed name), `url` (source URL), `title` and `link` (output channel info) |

No other functions are available yet: there is no network access, file access, system command, environment variable or sleep.

## Available Lua library

- `string`, `table`, `math`, `utf8` (no `string.dump`).
- Base functions: `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, `rawset`.
- Not available: `print` (use `ctx.log`), `pcall`, `xpcall`, `setmetatable`, `getmetatable`, `load`, `require`, `io`, `os`, `debug`, `coroutine`, `collectgarbage`, `_G`.
- Lua 5.5: for-loop control variables are read-only; copy them to a local before changing them. Strings are byte strings: use `utf8.len` and `utf8.offset` for character counts of non-ASCII text.

## Limits per run

CPU steps, memory and a total time of 120 seconds. Exceeding a limit makes the result fail.

## Examples

Filter items by title and tidy the title:

```lua
function process(item, ctx)
  if item.title:find("Sponsored", 1, true) then
    return nil
  end
  item.title = item.title:gsub("^%s*%[[^%]]*%]%s*", "")
  return item
end
```

Add a category and keep a short description:

```lua
local MAX = 200

function process(item, ctx)
  item.categories[#item.categories + 1] = ctx.feed.name
  if utf8.len(item.description) and utf8.len(item.description) > MAX then
    item.description = item.description:sub(1, utf8.offset(item.description, MAX + 1) - 1) .. "…"
  end
  return item
end
```
