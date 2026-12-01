# Moonfeed Project Specification

Nov 30, 2026 · @eterna suno (revised Dec 1, 2026: tracked items and dispatch, single job queue, no retries for failures, full fetches, output item identity, RSS field names, Lua 5.5; LLM quotas deferred)

## 1. Overview

Moonfeed is a self-hosted, single-user RSS post-processing service. It subscribes to upstream feeds, processes new items with a per-feed Lua script, and serves a processed RSS URL for a feed reader.

**Problem**: many feeds carry only summaries, have poor titles, or mix in unwanted items. Each feed has different problems, so the user writes a script per feed, usually with the help of an LLM.

**Goals**

- Get full text: request the web page directly, or let the script switch to Browserless rendering.
- Rewrite titles and generate summaries with an LLM.
- Filter unwanted items.
- Low resource use: one Go binary and one SQLite database.
- Controlled script runtime: only injected functions are available, so LLM-facing docs only need to describe those.

**Non-goals**

- Multiple users.
- Turning RSS into podcasts (existing services do this).
- Manually re-running processed items.
- Bundling a Browserless deployment.

The core business rules in [core.feature](core.feature) (Gherkin) take precedence. This specification summarizes rules and scope; [design.md](design.md) describes the implementation. On conflict, core.feature wins, then this document.

## 2. Tech stack

Go and SQLite on the backend, golua (Lua 5.5) for scripts, SolidJS 2 for the frontend. The frontend build is embedded in the Go binary with `embed`, so deployment is a single file. All languages and dependencies use their latest stable versions; nothing is pinned to an old version.

| Layer | Choice | Reason |
| --- | --- | --- |
| Backend | Go (latest stable, currently 1.27) | Single binary, low idle memory |
| Database | SQLite (WAL, pure Go driver) | No deployment; the job queue is a table, no Redis |
| Script runtime | arnodel/golua (latest, currently v0.4.1, Lua 5.5) | VM step, memory and time limits (alpha) |
| Feed parsing | gofeed | RSS, Atom and JSON Feed |
| Readability | readeck/go-readability | Pure Go; the go-shiori version is archived |
| Frontend | SolidJS 2, Tailwind CSS 4 + daisyUI 5 | Small output; built-in daisyUI classes instead of custom CSS; Chinese and English UI |
| Script editor | CodeMirror 6 | Framework-agnostic, Lua mode from legacy-modes, lighter than Monaco |
| Rendering | Browserless (third-party service) | Not self-hosted; configured in settings |

golua v0.4.1 passes the allowlist, Lua 5.5, infinite loop, table growth, long string and time limit tests (including `-race`) on Go 1.27 (milestone 0). It panics on compile errors under a memory limit, so the sandbox compiles outside the limits and recovers panics (design 10.1). Go host calls must implement their own cancellation and response size limits. VM memory accounting covers metered allocations only; a process-wide memory cap is still unverified. If the runtime changes, re-verify Lua 5.5, `utf8` and the resource limit contract first.

## 3. Architecture

The scheduler fetches each feed's source on its interval and, in one commit, updates the feed's tracked items and dispatches jobs. Workers claim jobs, run the feed's current process script in the Lua sandbox, and write the result as an output item. The RSS endpoint only reads output items. The web UI manages feeds, scripts and settings, and runs drafts (trial runs) through the same executor.

Upstream items are not stored on their own: raw data exists only as a job parameter, and results are stored as output items.

## 4. Processing flow

**Terms**: a feed's retention count is N (global default, per-feed override). In a successful fetch, the first N distinct dedup keys in upstream list order are the tracked items. A successful fetch means the upstream returned 200 and parsed into at least one item; anything else is a failed fetch.

1. **Fetch**. Each feed is fetched on its interval plus random jitter, one fetch per feed at a time. Every fetch is a plain GET without cache validators. A failed fetch only records the error; tracked items, jobs and output items stay unchanged. After a restart, fetching resumes from the stored next fetch time.
2. **Tracked items and dispatch**. After a successful fetch, one commit:
   - deletes tracked items outside the new set, with their jobs and output items;
   - records each tracked item's list position (strict upstream order, publication time ignored);
   - creates a job, carrying this fetch's upstream item, for each tracked item that has no job and either no output item or a "failed" one;
   - clears the fetch error. If the commit fails nothing changes and the next fetch starts over.
   - Dedup key uses lowercase hex SHA-256 of `link + "\x00" + title + "\x00" + body` from the full upstream item before truncation, with no normalization. The body is `content`, or `description` when `content` is empty.
   - A new N takes effect at the next successful fetch. An item that leaves the tracked items and comes back is treated as new.
3. **Run jobs**. Workers claim jobs atomically, with global concurrency 2 by default. A run uses the feed's process script **as it is at that moment**; an empty script returns the item unchanged. A job's upstream item never changes after creation.
   - Valid `item` returned: result "processed".
   - `nil` returned: result "filtered" (stored as well, just not in the RSS, so it is not processed again).
   - Error or invalid return value: result "failed", storing the upstream item and the error, **no retry**. If the item is still tracked at the next successful fetch, the dispatch rule processes it again, with no attempt limit.
4. **Commit results**. One commit checks that the job still exists, writes the result and deletes the job. If the job is gone (the item left the tracked items or the feed was deleted), the result is discarded. A failed result on top of a failed output item updates it in place, keeping its id and creation time; every other result deletes the existing output item (if any) and creates a new one.
5. **Save scripts**. A non-empty script is checked for syntax and a `process` definition before saving; saving an empty script clears it. Saving never creates, changes or reorders jobs.
6. **Startup recovery**. On startup of the single instance, jobs whose result was not committed run again. Items already committed as failed wait for the next successful fetch.
7. **Cleanup**. Tracked items bound the number of items, so no extra cleanup is needed in the core phase.

## 5. Script specification

Each feed may have one Lua 5.5 process script defining `process(item, ctx)`. Scripts are usually written by an LLM, so the sandbox exposes a small standard library and the LLM-facing docs only describe injected functions and the conventions below, not Lua syntax (but they mention that Lua 5.5 for-loop variables are read-only).

**Sandbox**

- Separate environment exposing only `string`, `table`, `math`, `utf8` and an explicit list of base functions.
- `io`, `os`, `debug`, `package`, `require`, `load`, `loadfile`, `dofile`, `pcall`, `setmetatable` and similar entry points are unavailable. Failures show the Lua error and script location.

**Item fields** (named after RSS 2.0 elements)

| Field | RSS 2.0 element |
| --- | --- |
| `title` | `<title>` |
| `link` | `<link>` |
| `description` | `<description>` |
| `content` (HTML string) | `<content:encoded>` |
| `author` | `<author>` / `<dc:creator>` |
| `categories` (string sequence) | `<category>` |
| `pubDate` | `<pubDate>` |

- All fields are writable. `pubDate` is pre-filled with the upstream publication time (RFC 3339) and is empty when missing or unparsable.
- The dedup key and the RSS GUID are maintained by the host and not exposed to scripts.

**Return value validation** (identical for real runs and trial runs)

- Must be a table containing only the fields above, with correct types; missing fields are empty.
- `pubDate` must be RFC 3339 or empty.
- `title` and `description` must not both be empty.
- Anything else is an invalid return value, and the result is "failed". HTML is sanitized before publishing.

**Three ways to finish**

| Script ending | Result | Host behaviour |
| --- | --- | --- |
| `return item` | processed | Stored as an output item and published in the RSS |
| `return nil` | filtered | Stored as an output item, not published |
| `error("reason")` or a runtime error | failed | The upstream item is published with an error notice; processed again at the next successful fetch |

To "try later", call `error()`. To "publish the summary as is", keep going and `return item`.

**Limits** (per item per run): CPU steps, memory, about 120 seconds of total time, and call limits for external functions.

**Trial run**. The editor's trial run fetches the source ad hoc, takes the first 3 items in list order, runs the current draft on each, and shows each before/after comparison, logs and errors as soon as it finishes. It creates no jobs or output items, does not save the draft and does not affect scheduled fetching. External calls (fetch and LLM in later phases) really happen.

**Example** (later phases): get full text, fall back to Browserless, then rewrite the title with an LLM.

```lua
function process(item, ctx)
  local res = ctx.fetch(item.link)
  local article = res and ctx.extract(res.body, res.url)
  if not article or (utf8.len(article.text) or 0) < 200 then
    res = ctx.fetch(item.link, { browser = true })
    article = res and ctx.extract(res.body, item.link)
  end
  if article then
    item.content = article.content
    local title, err = ctx.llm("Write an accurate title for this article. Output only the title:\n" .. article.text)
    if not title then
      error(err)
    end
    item.title = title
  end
  return item
end
```

## 6. Injected function API

The core phase provides only `ctx.log` and `ctx.feed`; the rest arrives in later milestones. Ordinary failures return `nil, err`.

| Function | Phase | Returns | Notes |
| --- | --- | --- | --- |
| `ctx.log(...)` | core | nothing | Writes a log line; shown in trial runs, written to the service log in real runs |
| `ctx.feed` | core | table (read-only) | Feed `name`, source `url` (nil for non-URL sources later), channel `title` and `link` |
| `ctx.fetch(url, opts?)` | fetch | `{status, headers, body, url}` | opts: `method`, `headers`, `body`, `timeout`, `browser`. Direct request by default; `browser = true` only uses Browserless, without fallback. `url` is the final URL after redirects |
| `ctx.extract(html, base_url)` | fetch | `{title, content, text, byline}` | Extracts the article from HTML without requests. `content` is sanitized HTML, `text` is plain text; relative links become absolute |
| `ctx.html.select(html, css)` | fetch | element list | Each element is a plain table: `text`, `html` (outer HTML including the element), `attrs` |
| `ctx.llm(prompt, opts?)` | LLM | string or table | opts: `system`, `model`, `max_tokens`, `json`. With `json = true` the host parses JSON and returns a table |

**Handled by the host**

- `fetch`: response size limit, timeout, SSRF protection; Shift\_JIS, EUC-JP, GBK and other encodings are converted to UTF-8.
- `fetch` with `browser = true` when Browserless is not configured returns `nil, "browserless not configured"`.
- `llm` may be called at most once per run; the script decides how to degrade or whether to `error()`.

**Never provided**: file access, system commands, environment variables, `sleep`.

## 7. Feed output

Each feed serves a standard RSS 2.0 URL based on its immutable feed ID, without login. Renaming the feed, editing the channel info or changing the source keeps the URL.

- **Channel**: the feed's channel info (title, description, link, language, image). The user maintains it and can fill the form with "Read from upstream"; fetching never overwrites it.
- **Items**: only "processed" and "failed" output items, ordered by list position in the latest successful fetch. The description of a "failed" item starts with a processing-failure notice and the latest error (added only when rendering, never written into job data).
- **GUID**: the output item's own id, `isPermaLink="false"`. Only a newly created output item gets a new GUID: a failed item that later succeeds gets a new GUID, and so does an item that left the tracked items and came back.
- **pubDate**: the output item's `pubDate` field, or the output item's creation time when it is empty. Items without a script, items returned unchanged and failed items carry the upstream time, so the upstream time is the default.
- The first version has no feed authentication. Deploy on a private network or behind a reverse proxy with access control.

## 8. Settings

All external services are configured in the settings page.

| Group | Items | Phase |
| --- | --- | --- |
| Global | worker concurrency, minimum fetch interval, default fetch interval, default retention count | core |
| Fetching | User-Agent, timeout, response size limit | core (also used for upstream fetches) |
| Browserless | endpoint, token; empty means disabled | fetch |
| LLM | base URL, API key, default model, timeout | LLM |
| Feed | fetch interval, retention count (empty uses the global default) | core |

The LLM client targets the OpenAI-compatible API without per-vendor adapters. The LLM API key and Browserless token are stored in plain text in the database; the database file has mode 0600, and the UI and logs only show masks.

LLM usage tracking and daily limits are deferred until the core is working (see section 11).

## 9. Resources and security

The service should idle at a few dozen MB; the heaviest component, Browserless, is a third-party service.

**Resources**

- Worker concurrency 2 by default. Trial runs reuse the execution limits with their own concurrency limit.
- Minimum fetch interval 15 minutes; each fetch is a full GET bounded by the response size limit.
- SQLite in WAL mode; tracked items bound the item count.
- HTTP response size, script CPU steps, metered VM memory and total time are limited. Host network calls use the remaining execution time as their deadline, covering redirects and body reads.

**Security**

- Web UI: single-user password login, password from an environment variable; the service refuses to start without it. Feed output URLs need no login.
- Script sandbox: allowlisted standard library, injected functions only.
- Upstream fetches and direct script fetches share one egress policy: private and loopback targets are rejected, connections use the validated address, and redirects are re-validated. The admin-configured LLM base URL and Browserless endpoint are not checked against private ranges (both are third-party services by convention); target URLs sent to Browserless are still checked.
- Data directory mode 0700, database files 0600. Credentials are hidden in logs, previews and errors.

## 10. Milestones

Get the core business (every scenario in core.feature) working first, then add external services.

0. **Upgrade**. devenv, `go.mod` and all dependencies on the latest versions (Go 1.27, golua v0.4.1); `devenv shell -- lua-test` passes.
1. **Core business**. Feed management (with "Read from upstream"), admin login, scheduled fetching, tracked items and dispatch, job queue and workers, Lua sandbox (`ctx.log`, `ctx.feed`), return value validation, script saving, trial runs, CodeMirror editor, injected function docs with a copy button, zh/en UI, admin status display, RSS output. Acceptance: every core.feature scenario.
2. **Fetch**. `ctx.fetch` (encoding conversion, egress policy, Browserless), `ctx.extract`, `ctx.html.select`, Browserless settings.
3. **LLM**. LLM settings, `ctx.llm` (including `json`).
4. **Finish**. Execution records and log page, scheduled cleanup, deployment docs.

**Fetch phase acceptance**: Given Browserless is disabled or enabled, When a script requests browser rendering, Then it gets a configuration error it can degrade on, or the rendered result. Direct fetches, browser rendering and LLM calls all respect the total execution time limit.

## 11. Deferred / to consider later

| Feature | When it may be needed |
| --- | --- |
| Script source (a script that fetches and returns items instead of an RSS URL) | When a site has no usable feed; the schema already allows new source kinds |
| LLM usage tracking and daily token limit | After the core works and the LLM is integrated |
| Rerun limit for persistently failing items | When reruns cost money after the LLM is integrated |
| Conditional requests (ETag / Last-Modified) | When full fetches cost too much bandwidth or upstream load |
| Execution records and log page | Finish milestone |
| Feed authentication (Basic auth or signed URLs) | When output URLs must be public |
| `ctx.json` | A feed needs a JSON API; likely the first addition |
| `ctx.html.text`, `ctx.html.remove` | Full-text feeds cost too many tokens; fine-grained node cleanup |
| `ctx.re` (RE2) | Lua patterns are not enough for CJK text |
| `ctx.text`, `ctx.url`, `ctx.time` | Character truncation, URL parameter edits, parsing dates from content |
| `ctx.store` (per-feed KV) | State across items |
| `markdown(html)` | Cheaper LLM input |
| Manual rerun | Reprocess finished items after changing a script |
| Script version history | Compare or roll back scripts |
| "Generate script with LLM" in the editor | Injected function docs as a fixed system prompt |
| Podcast output | An `item.enclosure` field would extend it; the design does not block it |
