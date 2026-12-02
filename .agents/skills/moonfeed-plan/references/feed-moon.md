# Moonfeed Project Specification

Nov 30, 2026 · @eterna suno (rewritten Dec 2, 2026: subscriptions are configuration only, scripts process several subscriptions per run and publish a complete feed, per-script cache; the previous per-feed job model is dropped and its code will be rewritten)

## 1. Overview

Moonfeed is a self-hosted, single-user RSS post-processing service. The user saves upstream RSS/Atom subscriptions, writes Lua scripts that each select any number of them, and every script publishes its own RSS URL for a feed reader.

**Problem**: many feeds carry only summaries, have poor titles, mix in unwanted items, or are more useful merged or summarized. The user writes scripts, usually with the help of an LLM.

**Goals**

- Get full text: request the web page directly, or switch to Browserless rendering.
- Rewrite titles, summarize, merge or filter items with an LLM.
- Low resource use: one Go binary and one SQLite database.
- Controlled script runtime: only injected functions are available, so LLM-facing docs only need to describe those.

**Non-goals**

- Multiple users.
- A reader UI: users never browse upstream items in Moonfeed.
- Tracking which upstream items were processed.
- Turning RSS into podcasts; bundling a Browserless deployment.

The core business rules in [core.feature](core.feature) (Gherkin) take precedence. This specification summarizes rules and scope; [design.md](design.md) describes the implementation. On conflict, core.feature wins, then this document.

## 2. Tech stack

Go and SQLite on the backend, golua (Lua 5.5) for scripts, SolidJS 2 for the frontend. The frontend build is embedded in the Go binary with `embed`, so deployment is a single file. All languages and dependencies use their latest stable versions; nothing is pinned to an old version.

| Layer | Choice | Reason |
| --- | --- | --- |
| Backend | Go (latest stable, currently 1.27) | Single binary, low idle memory |
| Database | SQLite (WAL, pure Go driver) | No deployment |
| Script runtime | arnodel/golua (latest, currently v0.4.1, Lua 5.5) | VM step, memory and time limits (alpha) |
| Feed parsing | gofeed | RSS and Atom |
| Readability | readeck/go-readability | Pure Go; the go-shiori version is archived |
| Frontend | SolidJS 2, Tailwind CSS 4 + daisyUI 5 | Small output; built-in daisyUI classes instead of custom CSS; Chinese and English UI |
| Script editor | CodeMirror 6 | Framework-agnostic, Lua mode from legacy-modes, lighter than Monaco |
| Rendering | Browserless (third-party service) | Not self-hosted; configured in settings |

golua v0.4.1 passes the allowlist, Lua 5.5, infinite loop, table growth, long string and time limit tests (including `-race`) on Go 1.27. It panics on compile errors under a memory limit, so the sandbox compiles outside the limits and recovers panics. Go host calls must implement their own cancellation and response size limits. VM memory accounting covers metered allocations only; a process-wide memory cap is still unverified. If the runtime changes, re-verify Lua 5.5, `utf8` and the resource limit contract first.

## 3. Architecture

- **Subscriptions** are configuration: name, URL, N. Nothing is fetched on a timer and no upstream item is stored.
- **Scripts** have a name, code, an interval and a set of selected subscriptions; a subscription may be selected by many scripts.
- The **scheduler** starts each script's run on its interval. A run executes the saved code once in the Lua sandbox; the script fetches its selected subscriptions live through `ctx.feeds()`. The returned feed is validated, rendered and committed as the output.
- The **RSS endpoint** only reads the stored output of each script.
- The **web UI** manages subscriptions, scripts and settings, and runs drafts (trial runs) through the same executor.

## 4. Processing flow

1. **Schedule**. The scheduler polls for due scripts every 5 minutes; times are not exact. A new script is due immediately. After that, each run's next run is set when it finishes: finish time plus the script's interval (default from settings, minimum 15 minutes). Nothing is scheduled while a run executes, so at most one run per script executes at a time. Changing the interval of an idle script moves its next run to the last finish time plus the new interval, or now if that has passed. Runs and trial runs share a global concurrency limit (default 2). After a restart, a run that was in progress is recorded as failed, finishing at the restart time.
2. **Snapshot**. A scheduled run reads the script code and its selected subscriptions (URL and N) inside the same transaction that claims it; a trial run reads the requested subscriptions in one read transaction. Nothing is held open while fetching or running Lua. Configuration changes made during the run take effect at the next run.
3. **Execute**. Run the script file once as the entry point, with `ctx` as its only global.
4. **Fetch on demand**. The first `ctx.feeds()` call fetches every selected subscription in the snapshot with a plain GET through the egress policy, within the run deadline and the response size limit. A fetch succeeds only if the body parses as RSS or Atom; a valid feed with no items succeeds. Any failed fetch makes `ctx.feeds()` raise an error, which fails the run. A run that never calls `ctx.feeds()` fetches nothing; later calls return the same data.
5. **Build input**. For each subscription: take the first N upstream items in list order, compute fingerprints, keep the first occurrence of each fingerprint. Subscriptions are ordered by creation time, then id. The total decoded input of a run is bounded.
6. **Validate and render**. Validate the return value (section 5) and render the RSS document before committing anything.
7. **Commit**. One write transaction replaces the output, records success and sweeps the cache, even if the configuration changed during the run. If the script was deleted meanwhile, the commit writes nothing.
8. **Failure**. Fetch failures, Lua errors, resource limits and invalid return values fail the run. The previous output stays; the script shows the latest failure reason. Failures are not retried before the next tick. Only the latest status and reason are kept, with a bounded reason length.

**Fingerprint**: lowercase hex SHA-256 over upstream `title`, `description`, `content`, `link` in that order, each encoded as a presence byte plus length-prefixed UTF-8. A missing or empty upstream field is nil (feed parsers cannot tell them apart). Changing any of the four fields produces a new fingerprint. `ctx.hash` uses the same framing and does distinguish nil from the empty string.

## 5. Script specification

A script is a Lua 5.5 file executed top to bottom as the entry point. Its only global is `ctx`; helpers are top-level local functions, and a top-level `return` yields the feed. Saving only checks syntax. Scripts are usually written by an LLM, so the sandbox exposes a small standard library and the LLM-facing docs only describe `ctx` and the return value (and mention that Lua 5.5 for-loop variables are read-only).

**Sandbox**

- Separate environment exposing only `string`, `table`, `math`, `utf8` and an explicit list of base functions.
- `io`, `os`, `debug`, `package`, `require`, `load`, `loadfile`, `dofile`, `pcall`, `setmetatable` and similar entry points are unavailable. Errors fail the run and show the Lua error and script location.

**Input**: `ctx.feeds()` returns

```lua
{
  { id, url, title, link, description,          -- subscription and upstream channel
    items = { { id, title, link, description, content, pub_date }, ... } },
  ...
}
```

| Field | RSS 2.0 | Atom |
| --- | --- | --- |
| `title` | `<title>` | `<title>` |
| `link` | `<link>` | `<link rel="alternate">` |
| `description` | `<description>` | `<summary>` |
| `content` | `<content:encoded>` | `<content>` |
| `pub_date` | `<pubDate>` | `<published>`, else `<updated>` |

- `id` is the fingerprint, unique within a subscription. Items keep upstream order.
- Text fields may be nil. `pub_date` is integer UTC milliseconds, nil when missing or unparsable.
- A script without subscriptions gets an empty array.

**Return value** (identical for runs and trial runs)

```lua
return {
  title = "...", link = "...", description = "...",
  items = { { guid = "...", title = "...", link = "...", description = "...", pubDate = 0 }, ... },
}
```

- Every listed field is required, strings must be valid UTF-8, `pubDate` is integer UTC milliseconds, `items` is a dense array (possibly empty).
- `guid` values are unique, non-empty and contain no characters forbidden in XML.
- Unknown fields or wrong types are invalid, and so is ending without returning a table. Any invalid value fails the whole run, naming the item index and field.
- There is no history: each run returns the complete feed.

**Limits** (per run): CPU steps, metered VM memory, a total run deadline starting when the run starts (default 10 minutes), bounded input and rendered output size. LLM calls are not limited per run; they share the global daily token limit.

**Trial run**. The editor runs the current draft once with the selected subscriptions fetched live, the same validation and rendering, and shows the rendered result, logs and errors. It never writes the output, run state or cache, and never saves the draft; LLM usage still counts toward the daily limit. Its cache access is read-only: stored values are returned, misses run `fn` and keep the result only in memory for the rest of that trial, and no entry is written or marked as used. Trial runs and real runs of the same script run independently.

## 6. Injected function API

Ordinary failures of external functions return `nil, err`.

| Function | Phase | Returns | Notes |
| --- | --- | --- | --- |
| `ctx.feeds()` | core | array | Selected subscriptions, fetched live on the first call and reused for the run; raises an error if any fetch fails |
| `ctx.log(...)` | core | nothing | Shown in trial runs; real runs keep the latest run's lines and show them on the script page |
| `ctx.now()` | core | integer | Current UTC milliseconds (injected clock) |
| `ctx.hash(...)` | core | string | Lowercase hex SHA-256; arguments are strings or nil, framed like the fingerprint |
| `ctx.cache(key, fn)` | core | value | See below |
| `ctx.fetch(url, opts?)` | fetch | `{status, headers, body, url}` | opts: `method`, `headers`, `body`, `timeout`, `browser`. `browser = true` only uses Browserless. `url` is the final URL |
| `ctx.extract(html, base_url)` | fetch | `{title, content, text, byline}` | Readability extraction without requests; `content` is sanitized HTML |
| `ctx.html.select(html, css)` | fetch | element list | Each element: `text`, `html`, `attrs` |
| `ctx.llm(prompt, opts?)` | LLM | string or table | opts: `system`, `model`, `max_tokens`, `json`. Returns `nil, "daily token limit exceeded"` once the daily limit is used up |

**`ctx.cache(key, fn)`**

- Per-script store; `key` is a non-empty string (usually built with `ctx.hash`).
- A stored key returns its value without calling `fn`; presence decides a hit, so `false` is a valid value.
- On a miss, `fn` runs: an error propagates and nothing is stored; `nil` is returned and not stored; any other value is stored immediately and returned.
- Storable values: strings (valid UTF-8), booleans, finite numbers (integers preserved exactly), and tables of these that are either dense arrays or string-keyed maps, without cycles. Anything else raises an error. A returned value equals what a later hit returns.
- Entry size, entry count and total bytes per script are bounded. At capacity, the value is returned without being stored.
- Every read or write marks the entry with the current run id. After a successful run, entries not marked by that run are deleted in the commit. Failed runs delete nothing, and their writes stay.
- Saving new code keeps the cache. Deleting the script deletes it.

**Daily token limit**: one global limit shared by all scripts and trial runs, reset at 00:00 UTC. Usage is the input plus output tokens reported by the LLM API. Calls already in flight complete, so a day may slightly exceed the limit.

**Handled by the host**: response size limits, timeouts and the egress policy for `ctx.fetch`; encodings such as Shift\_JIS, EUC-JP and GBK are converted to UTF-8; `browser = true` without Browserless configured returns `nil, "browserless not configured"`.

**Never provided**: file access, system commands, environment variables, `sleep`.

## 7. Output

- Each script serves RSS 2.0 at a URL based on its immutable id, without login. Renaming or editing the script keeps the URL.
- The output is the rendered result of the latest successful run, replaced as a whole. Before any success, and after the script is deleted, the URL returns 404.
- Channel `title`, `link`, `description` come from the return value. Items keep the returned order.
- `guid` is emitted with `isPermaLink="false"`; `pubDate` is RFC 822; `description` is sanitized HTML rendered as `<description>`. Text is escaped and characters forbidden in XML are removed from every field except `guid`.
- Removing a subscription from a script, or deleting it, leaves the published output unchanged until the next successful run.
- No output authentication in this version. Deploy on a private network or behind a reverse proxy with access control.

## 8. Settings

| Group | Items | Phase |
| --- | --- | --- |
| Global | concurrency, minimum and default script interval, default N, run deadline | core |
| Fetching | User-Agent, timeout, response size limit | core |
| Cache | entry size, entry count and total bytes per script | core |
| Browserless | endpoint, token; empty means disabled | fetch |
| LLM | base URL, API key, default model, timeout, daily token limit | LLM |

The LLM client targets the OpenAI-compatible API without per-vendor adapters. Secrets are stored in plain text in the database; the database file has mode 0600, and the UI and logs only show masks.

## 9. Resources and security

- The service should idle at a few dozen MB.
- Run input, rendered output, HTTP responses, script CPU steps, metered VM memory, cache size and total run time are bounded. Host calls use the remaining run time as their deadline, covering redirects and body reads.
- Web UI: single-user password login, password from an environment variable; the service refuses to start without it. Output URLs need no login.
- Subscription fetches and `ctx.fetch` share one egress policy: HTTP(S) only, private and loopback targets rejected, every redirect re-validated, connections made to the validated address. The admin-configured LLM base URL and Browserless endpoint are not checked against private ranges; target URLs sent to Browserless are.
- Data directory mode 0700, database files 0600. Credentials are hidden in logs, previews and errors.
- Fail fast: database errors are not retried or worked around. Background work logs the error and exits the process; an operator fixes the cause and restarts, and startup recovery marks interrupted runs as failed.

## 10. Milestones

The existing implementation follows the previous model and is deleted and rewritten.

1. **Core business**. Admin login, subscriptions, scripts with selection and interval, scheduler, live fetching, Lua sandbox (`ctx.feeds`, `ctx.log`, `ctx.now`, `ctx.hash`, `ctx.cache`), validation, rendering and output, script saving, trial runs, CodeMirror editor, injected function docs with a copy button, zh/en UI, status display. Acceptance: every core.feature scenario.
2. **Fetch**. `ctx.fetch` (encoding conversion, egress policy, Browserless), `ctx.extract`, `ctx.html.select`, Browserless settings.
3. **LLM**. LLM settings, `ctx.llm` (including `json`), token usage tracking and the daily token limit.
4. **Finish**. Run history (the newest 50 scheduled runs per script with status, times, item count, error and logs, on the script page; trial runs are not recorded), deployment docs.

## 11. Deferred / to consider later

| Feature | When it may be needed |
| --- | --- |
| Coalescing concurrent fetches of the same URL | Several scripts share a subscription and upstreams rate-limit |
| Conditional requests (ETag / Last-Modified) | Full fetches cost too much bandwidth |
| Output authentication (token in URL or Basic auth) | Output URLs must be public |
| Time-based statistics on the home page (runs in the last 24 h, success rate) | Run history exists (M4); add when wanted |
| `ctx.json`, `ctx.re`, `ctx.text`, `ctx.url`, `ctx.time`, `markdown(html)` | Specific scripts need them |
| Upstream author, categories, enclosures in the input | Scripts need them; enclosures would allow podcast output |
| Script version history, "Generate script with LLM" | Comparing or rolling back scripts; editor assistance |
