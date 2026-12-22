# Moonfeed Project Specification

Describes the implemented behavior. Business rules with acceptance scenarios are in [core.feature](core.feature); how things are built is in [design.md](design.md).

## 1. Overview

Moonfeed is a self-hosted, single-user RSS post-processing service. The user saves upstream RSS/Atom feeds, writes Lua scripts that each select any number of them, and every script publishes its own RSS URL for a feed reader.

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
| Script runtime | arnodel/golua (latest, currently v0.4.1, Lua 5.5) | VM memory and time limits (alpha) |
| Feed parsing | gofeed | RSS and Atom |
| Readability | readeck/go-readability | Pure Go; the go-shiori version is archived |
| Frontend | SolidJS 2, Tailwind CSS 4 + daisyUI 5 | Small output; built-in daisyUI classes instead of custom CSS; Chinese and English UI |
| Script editor | CodeMirror 6 | Framework-agnostic, Lua mode from legacy-modes, lighter than Monaco |
| Rendering | Browserless (third-party service) | Not self-hosted; configured in settings |

golua v0.4.1 passes the allowlist, Lua 5.5, infinite loop, table growth, long string and time limit tests (including `-race`) on Go 1.27. It panics on compile errors under a memory limit, so the sandbox compiles outside the limits and recovers panics. Go host calls use the run context and enforce their own response size limits. VM memory accounting covers metered allocations only. Each worker also has a Go memory watchdog (section 9). If the runtime changes, re-verify Lua 5.5, `utf8` and the resource limit contract first.

## 3. Architecture

- **Feeds** configure upstream sources by name, URL and maximum item count N. Scripts fetch feed data on demand and upstream items are never stored.
- **Scripts** have a name, code, status, interval, timeout, VM memory limit, cache size and selected feeds. A feed can be selected by many scripts. A script’s interval and limits and a feed’s item limit can each override or follow the corresponding global default.
- The **scheduler** schedules runs for active scripts. A run executes the saved code once in the Lua sandbox; the script fetches its selected feeds live through `ctx.feeds()`. The returned feed is validated, rendered and committed as the output.
- Each scheduled or trial run starts `moonfeed worker` from the same binary (`os.Executable()`). The worker exits when the run ends. It starts with an empty environment (Windows passes only `SYSTEMROOT`) and reads no configuration or database.
- The **worker** runs golua, fetches and parses feeds, and handles `ctx.http.fetch`, `ctx.http.unblock`, `ctx.html.extract`, `ctx.html.select`, `ctx.json`, `ctx.time.parse`, `ctx.hash`, `ctx.time.now` and `ctx.sleep`. The **service** handles SQLite cache access and LLM calls, checks the daily token quota and records each dispatched call. Log lines stream to the service during the run and survive worker termination once received.
- One **HTTP listener** serves stored RSS outputs, the web UI, the internal API and the external API under separate paths.
- The **web UI** manages feeds, scripts, settings and API tokens, runs drafts (trial runs) through the same executor, and can queue a saved script to run at the next poll from the home list.

## 4. Processing flow

1. **Schedule**. The scheduler polls for due scripts every 5 minutes. A new script defaults to active and is due immediately. Pausing clears its schedule and lets any current run finish. At finish, an active script is due again at the finish time plus the effective interval read at that moment. While a scheduled run executes, the script has no next run time. Resuming an idle script or changing an active idle script’s effective interval schedules the later of now and the latest finish plus the effective interval, or now if it has never run. Running an active idle script now makes it due no later than now (an earlier due time is kept), so the next poll picks it up within the global concurrency limit; running or paused scripts are rejected. A paused script stays unscheduled when its interval changes. Changing the global default interval leaves existing due times in place. Scheduled runs and trials share a global concurrency limit (default 2); a due script that finds no free slot waits for a later poll, while a trial waits for a slot. On restart, an interrupted run finishes as a failure at the restart time and schedules another run only if the script is active.
2. **Snapshot**. A scheduled run reads code, selected feeds (URL and effective N) and effective execution limits in the transaction that claims its job. A trial reads the requested feeds in one read transaction. Transactions close before fetching or running Lua. Changes to the execution snapshot apply to subsequent runs.
3. **Execute**. Run the script file once as the entry point, with `ctx` as its only global.
4. **Fetch on demand**. The first `ctx.feeds()` call fetches every selected feed in the snapshot with a plain GET through the egress policy, within the run deadline and the response size limit. A fetch succeeds only if the body parses as RSS or Atom; a valid feed with no items succeeds. Any failed fetch makes `ctx.feeds()` raise an error, which fails the run. A run that never calls `ctx.feeds()` fetches nothing; later calls return the same data.
5. **Build input**. For each feed: take the first N upstream items in list order, compute item IDs, keep the first occurrence of each item ID. Feeds are ordered by creation time, then id.
6. **Validate and render**. Validate the return value (section 5) and render the RSS document before committing anything.
7. **Commit**. One write transaction checks that the job still owns the run ID, updates the schedule and records the result in run history. On success it also replaces the output if its content changed and sweeps the cache, even if the configuration changed during the run. If the job is gone or belongs to another run, the commit writes nothing.
8. **Failure**. Fetch failures, Lua errors, resource limits and invalid return values fail the run. The previous output stays and the script shows the latest failure reason. Failed runs follow the same scheduling rules as successful runs. The newest 50 scheduled runs are kept with bounded error messages.

**Item ID**: lowercase hex SHA-256 over the configured feed ID and the upstream `title`, `description`, `content`, `link` in that order, each encoded as a presence byte plus length-prefixed UTF-8. A missing or empty upstream field is nil (feed parsers cannot tell them apart). Including the feed ID makes the ID unique across feeds, so scripts use it directly as `guid` and in cache keys. Changing any of the four fields, or re-creating the feed, produces a new ID. `ctx.hash` uses the same framing and does distinguish nil from the empty string.

## 5. Script specification

A script is a Lua 5.5 file executed top to bottom as the entry point. Its only global is `ctx`; helpers are top-level local functions, and a top-level `return` yields the feed. Saving only checks syntax. Scripts are usually written by an LLM, so the sandbox exposes a small standard library and the LLM-facing docs only describe `ctx` and the return value (and mention that Lua 5.5 for-loop variables are read-only).

**Sandbox**

- Separate environment exposing only `string`, `table`, `math`, `utf8` and an explicit list of base functions.
- `io`, `os`, `debug`, `package`, `require`, `load`, `loadfile`, `dofile`, `pcall`, `setmetatable` and similar entry points are unavailable. Errors fail the run and show the Lua error and script location.

**Input**: `ctx.feeds()` returns

```lua
{
  { id, name, url, title, link, description,    -- configured feed ID, name and URL, then upstream channel fields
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

- `id` is the item ID, unique across feeds. Items keep upstream order.
- The configured feed `name` is always a string. Upstream text fields may be nil. `pub_date` is integer UTC milliseconds, nil when missing or unparsable.
- A script without feeds gets an empty array.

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

**Limits** (per run). Scheduled runs and trials use the effective VM memory limit (`memory_mib`), total timeout and worker memory watchdog (section 9). LLM calls share the global daily token limit.

**Trial run**. The editor runs the current draft once with the selected feeds fetched live, the same validation and rendering, and shows the rendered result, logs and errors. A trial works while the script is paused. It uses the draft’s timeout and memory options, or the global defaults. It leaves the output, job state and persisted cache untouched and does not save the draft. Its LLM calls still count toward the daily limit. Its cache access is read-only: stored values are returned, misses run `fn` and keep the result only in memory for the rest of that trial, and no entry is written or marked as used. Trial runs and real runs of the same script run independently.

## 6. Injected function API

Ordinary failures of external functions return `nil, err`.

Functions are grouped by domain: run primitives (`feeds`, `log`, `cache`, `hash`, `sleep`) sit directly on `ctx`; the others live in `ctx.http` (network requests), `ctx.html` (parsing fetched HTML without requests), `ctx.json`, `ctx.time` and `ctx.llm` (calls to the configured model). A single-function group gets its own table only when it belongs to one of these domains.

| Function | Returns | Notes |
| --- | --- | --- |
| `ctx.feeds()` | array | Feed data for the selected sources, fetched live on the first call (up to four feeds concurrently) and reused for the run. Fetch failures raise an error. If the decoded feed text exceeds the VM memory budget, the run fails with `feed data exceeds the memory limit` |
| `ctx.log(...)` | nothing | Shown in trial runs; real runs keep the latest run's lines and show them on the script page |
| `ctx.sleep(seconds)` | nothing | Waits 0–60 seconds (integer or fractional) without using CPU to pace requests to rate-limited sites. Raises `ctx.sleep: seconds must be a number` for non-numbers (including numeric strings) or `ctx.sleep: seconds must be between 0 and 60` for NaN or out-of-range values. Raises `ctx.sleep: exceeds the run deadline` without waiting if the wait would pass the deadline. Waiting counts toward the run timeout and keeps the execution-gate slot. Run cancellation interrupts the wait |
| `ctx.hash(...)` | string | Lowercase hex SHA-256; arguments are strings or nil, framed like the item ID |
| `ctx.cache(key, fn)` | value | See below |
| `ctx.http.fetch(url, opts?)` | `{status, headers, body, url}` | Direct requests. Options are `method`, `headers`, `body`, and `timeout`. `url` is the final URL |
| `ctx.http.unblock(url, opts?)` | string | Rendered HTML, or `nil, err` on ordinary failure. Options are `timeout` (1–3600 seconds, default 30, bounded by the run deadline), `proxy` (`"residential"` or `"datacenter"`, with no proxy when omitted), `navigation`, `wait_selector`, and `best_attempt`. For example, `wait_selector = { selector = "#content", visible = true, timeout = 20 }` waits for a visible match. The table requires a nonempty CSS `selector` string. Both `visible` (boolean) and `timeout` (1–3600 seconds, fractions allowed) are optional. Browserless defaults apply to omitted wait fields. With `best_attempt = true` (default `false`), Browserless returns the page as-is if the wait fails or times out. Keep `wait_selector.timeout` well below the request timeout when using `best_attempt` so the response has time to arrive. Moonfeed does not enforce this recommendation. `timeout = 90, navigation = { wait_until = "domcontentloaded", timeout = 60 }` tunes page navigation: `wait_until` is `"load"`, `"domcontentloaded"`, `"networkidle0"` or `"networkidle2"`, and `timeout` (1–3600 seconds, fractions allowed) is the navigation timeout. Both fields are optional and Browserless defaults apply to omitted ones (its navigation timeout is typically 30 seconds, independent of the request `timeout`); the request `timeout` and the run deadline still bound the whole call, so keep `navigation.timeout` below them. `"domcontentloaded"` combined with `wait_selector` avoids waiting for ads and images. |
| `ctx.html.extract(html, base_url)` | `{title, content, text, byline}` | Readability extraction without requests. `content` is sanitized HTML |
| `ctx.html.select(html, css, prop?, opts?)` | array of strings | CSS matches in document order, with an empty array for no matches. Omit `prop` for re-serialized outer HTML, use `textContent` for descendant text, or name an attribute (empty string if missing). `{ fragment = true }` preserves standalone table tags when the first element of the fragment is a table element and drops document wrappers. Invalid selectors return `nil, "invalid selector: ..."`. Results count against VM memory as they are built |
| `ctx.json.decode(text)` | value | Decodes one JSON value: objects become string-keyed tables, arrays become arrays, integers stay integers (out of int64 range they become floats), `null` becomes `nil`: an object field set to `null` is absent and `null` array elements are dropped, so later elements shift down. Returns `nil, "invalid JSON: ..."` for malformed input, trailing data or nesting deeper than 64, and `nil, "json too large"` for inputs over 5 MiB. Results count against VM memory |
| `ctx.json.encode(value)` | string | Encodes a string, boolean, finite number, `nil` (`null`) or a table that is a dense array or string-keyed map, without cycles and nested at most 64 deep. Object keys are sorted, an empty table encodes as `[]`, and floats keep a fractional part (`2.0`). Unsupported values raise an error naming the path, as do values whose encoding exceeds the VM memory limit |
| `ctx.time.now()` | integer | Current UTC milliseconds (injected clock) |
| `ctx.time.parse(text, layout, opts?)` | integer | Parses `text` with a Go reference-time `layout` (`time.ParseInLocation`) and returns UTC milliseconds. The only option is `tz`, a canonical IANA zone name (default UTC) used when the text has no offset; each `/`-separated segment starts with an uppercase letter and uses only letters, digits, `_`, `+` and `-`, at most 64 bytes in total, so `""`, `"Local"`, `localtime` and paths are rejected. A numeric offset in the text (`-07:00`, `-0700`, `-07`, `Z07:00`) overrides `tz`. A zone abbreviation (`MST`) is reliable only for `UTC`, `GMT` and abbreviations defined in `tz`; an abbreviation Go accepts but cannot resolve is read as offset 0 without an error (`CST` is UTC+0 without a matching `tz`). Text that does not match, values Go's parser rejects (such as February 30), or text over 256 bytes return `nil, "invalid time: ..."`; a layout over 256 bytes raises an error. Zone data is embedded as a fallback; host zone data, when present, takes precedence, so offsets follow the host's tzdata version |
| `ctx.llm.generate(prompt, opts?)` | string or table | Uses the model from settings. Options are `system` and `json`. Returns `nil, "llm request too large"` before dispatch if the prompt and system message total more than 16 MiB. Returns `nil, "daily token limit exceeded"` once the daily limit is used up |
| `ctx.llm.decide(state, questions, opts?)` | table | Sends a native System One decision request (`model`, `state`, `questions`) to the configured decision endpoint and returns its `answers` table, one answer per question name. `state` is a string or table; `questions` is a non-empty table of named question tables passed through unchecked (`type`, `instructions`, `criteria`). The only option is `model`, overriding the configured decision model. Returns `nil, "decision not configured"`, `nil, "decision request too large"` (over 16 MiB), `nil, "daily token limit exceeded"` or `nil, "decision returned HTTP <code>: ..."` on ordinary failure. Shares the LLM timeout and daily token limit |

**`ctx.cache(key, fn)`**

- Per-script store; `key` is a non-empty string (usually `item.id` with a purpose prefix, or `ctx.hash` over long or arbitrary strings).
- A stored key returns its value without calling `fn`, including when the value is `false`. A hit raises a Lua error before loading the value if its stored size exceeds the current memory limit.
- On a miss, `fn` runs: an error propagates and nothing is stored; `nil` is returned and not stored; an eligible value is stored immediately and returned.
- Storable values: strings (valid UTF-8), booleans, finite numbers (integers preserved exactly), and tables of these that are either dense arrays or string-keyed maps, without cycles. Anything else raises an error. A returned value equals what a later hit returns.
- The script’s effective `cache_mib` caps total stored bytes. If a value would exceed that budget or is too large for SQLite to store, `ctx.cache` returns it without storing it. The scheduler continues.
- Every read or write marks the entry with the current run id. After a successful run, entries not marked by that run are deleted in the commit. Failed runs delete nothing, and their writes stay.
- Saving new code keeps the cache. Deleting the script deletes it.
- The script page lists a saved script's entries (key, size, write time, total usage against `cache_mib`), shows one value on request (the first 1 MiB when larger) and deletes selected entries after confirmation. A run in progress may store a deleted key again.

**Daily token limit**. All scripts and trials share one limit, with 0 disabling the quota. Moonfeed logs every dispatched LLM request (`ctx.llm.generate` and `ctx.llm.decide`), including failures. The daily total sums reported input and output tokens from calls logged since 00:00 UTC. Calls without usage data add zero tokens. Calls already in flight complete, so a day may exceed the limit. The scheduler prunes calls older than 30 days.

**Handled by the worker**: response size limits, timeouts and egress checks for `ctx.http.fetch` and `ctx.http.unblock`. Direct fetches convert encodings such as Shift\_JIS, EUC-JP and GBK to UTF-8. `ctx.http.unblock` without an endpoint returns `nil, "browserless not configured"`.

**Never provided**: file access, system commands, environment variables, and blocking waits other than `ctx.sleep` (such as `os` or `io` sleep).

## 7. Output

- Each script’s RSS 2.0 output is served at `APP_URL/rss/{id}.xml`, where `id` is immutable. Renaming, editing or enabling protection keeps the URL.
- The output is the rendered result of the latest successful run. Changed content replaces it as a whole. Before any success, a public or authorized request returns 404. After script deletion the URL returns 404.
- The worker validates and renders the returned channel with the feed self URL built from `APP_URL`. The service publishes only changed content: a run with the same result keeps the stored XML and ETag. `lastBuildDate` and `Last-Modified` are the finish time of the run that last changed the content. Trial XML has no `lastBuildDate`. Validation and rendering errors bypass secret redaction.
- The worker refuses to send rendered XML larger than 4 × the VM memory limit + 32 MiB. If the XML exceeds this cap or SQLite cannot store it because of its size, the run fails with `rendered RSS is too large to store`. The previous output stays and the scheduler continues.
- Channel `title`, `link`, `description` come from the return value. Items keep the returned order.
- `guid` is emitted with `isPermaLink="false"`; `pubDate` is RFC 822; `description` is sanitized HTML rendered as `<description>`. Text is escaped and characters forbidden in XML are removed from every field except `guid`.
- Removing a feed from a script, or deleting it, leaves the published output unchanged until the next successful run.
- Outputs are public by default. A protected output accepts only HTTP Basic with the globally configured RSS username and password. If either setting is empty, nobody can read the protected output. Saving the toggle applies immediately without a new run. A previously public copy may remain in caches or readers.

## 8. Settings

| Group | Items |
| --- | --- |
| Scheduling defaults | `concurrency`, `default_interval_min`, `default_max_items`, `default_timeout_sec`, `default_memory_mib`, `default_cache_mib` |
| Fetching | `user_agent` |
| Browserless | `browserless_endpoint`, `browserless_token` |
| LLM | `llm_base_url`, `llm_api_key`, `llm_model`, `llm_timeout_sec`, `llm_daily_token_limit` |
| Decision | `decision_url` (full endpoint, e.g. `https://api.typesafe.ai/v1/systemone`), `decision_api_key` (secret), `decision_model` (e.g. `jev-latest`); no defaults; when the URL is set, a model and an API key are required on save |
| Output authentication | `rss_auth_username`, `rss_auth_password` (secret) |

Each script can override its interval, timeout, VM memory and total cache size. The initial global defaults are 60 minutes, 600 seconds, 128 MiB and 100 MiB, respectively. Each feed can override the global maximum item count (initially 20). Validation ranges are in section 13 of the [detailed design](design.md).

The worker uses the User-Agent and Browserless endpoint and token from a settings snapshot at run start. Changes to these settings apply to subsequent runs. The service keeps the LLM and decision API keys and reads current LLM and decision settings per call.

`ctx.llm.generate` targets the OpenAI-compatible chat API and `ctx.llm.decide` the native System One decision API (reference: TypeSafe `POST /v1/systemone`), both without per-vendor adapters; wrapped response envelopes and the OpenAI-style Decisions shape are not supported. Secrets are stored in plain text in the database; the database file has mode 0600, and the UI and logs only show masks.

## 9. Resources and security

- The service should idle at a few dozen MB.
- A run uses the script’s effective `memory_mib` for metered Lua VM allocations and as the byte budget for feed text and Go-side conversion of return and cache values. Exceeding the VM quota raises `memory limit exceeded`.
- The worker sets its Go soft limit to 2 × the VM memory limit + 64 MiB and its kill threshold to 2 × the VM memory limit + 128 MiB. With the default 128 MiB VM limit these are 320 MiB and 384 MiB. Two consecutive 10 ms samples strictly above the kill threshold cause exit 86, reported as `memory limit exceeded`. A single large allocation can exceed the threshold between samples. See section 7 of the [detailed design](design.md) for the calibration behind these thresholds (issue #1).
- At the run deadline the service kills the worker (`TerminateProcess` on Windows) and fails the run with `run deadline exceeded`. The service returns the result after any in-flight parent-side cache, LLM or decision call finishes. The worker’s network requests use the remaining run time, including redirects and body reads.
- A worker crash or protocol failure fails the run with a message starting with `internal script engine error: worker failed`. The service logs the redacted stderr tail (up to 8 KiB, when attached to the error). Panics in injected functions fail the run and preserve earlier logs. The sandbox reports `internal script engine error` for child-side panics, including panics from feed fetch goroutines. Parent-side cache or LLM panics use the worker failure form.
- The worker is trusted code. The process boundary isolates script resource use. Scheduled runs and trials share the execution gate (default two slots), with at most one worker per slot. Budget for the service process plus concurrency times the worker peak. A scheduled result costs the service about one copy of the rendered XML on receipt. Trials also decode the validated channel, with about 300 MiB of service memory growth for about 59 MiB of XML in calibration. `GOMEMLIMIT` configures the service’s soft limit.
- Fixed limits include a 15-minute minimum interval, a 30-second default fetch timeout, a 60-second maximum per `ctx.sleep` call, 5 MiB per HTTP response body for feed fetches, `ctx.http.fetch` and `ctx.http.unblock`, and 8 MiB per LLM reply. Inputs over 5 MiB to `ctx.html.extract` or `ctx.html.select` return `nil, "html too large"`; inputs over 5 MiB to `ctx.json.decode` return `nil, "json too large"`. Wrong argument types and unknown options raise an error. LLM call records are retained for 30 days.
- The single listener binds all interfaces at `PORT` (default `8080`). `APP_URL` is the required public origin. The admin password comes from the environment and is required at startup. The internal API requires a session and CSRF checks, with password login as the session entry point.
- API tokens are stored as hashes with a display hint. Plaintext is returned once on creation. A token expires at its optional deadline and deletion revokes it immediately. Bearer tokens are accepted only under `/external/` and grant no access to `/api/` or protected `/rss/` outputs. Keep credentials out of URLs and use HTTPS.
- The external API under `/external/api/v1` exposes script list, read, create and patch, draft trials, feed list and script documentation. Settings and token management are session-only. See the route table in section 13 of the [detailed design](design.md).
- Upstream feed fetches and `ctx.http.fetch` share one egress policy: HTTP(S) only, private and loopback targets rejected, every redirect re-validated, connections made to the validated address. The admin-configured LLM base URL and Browserless endpoint are not checked against private ranges; target URLs sent to Browserless are.
- Data directory mode 0700, database files 0600. Credentials are hidden in logs, previews and errors.
- Fail fast on unrecoverable errors. Expected conditions (missing records, a script deleted during its run, values too large for SQLite to store) are handled as normal results and never surface as database errors; an oversized RSS output fails the run and keeps the previous output, an oversized cache value is not stored. An unexpected database error in an HTTP request fails only that request (500). In background work (disk, I/O, corruption, or a bug) it is logged and the process exits; an operator fixes the cause and restarts, and startup recovery marks interrupted runs as failed.

## 10. Not implemented

These are deliberately absent; each row names the need that would justify it.

| Feature | Would be needed when |
| --- | --- |
| Coalescing concurrent fetches of the same URL | Several scripts share a feed and upstreams rate-limit |
| Conditional requests to upstream feeds (ETag / Last-Modified) | Full fetches cost too much bandwidth |
| Time-based statistics on the home page (runs in the last 24 h, success rate) | Trends across runs matter more than the per-script history |
| `ctx.re`, `ctx.text`, `ctx.url`, `ctx.time.format`, strftime-style time layouts, `markdown(html)` | Specific scripts need them |
| Upstream author, categories, enclosures in the input | Scripts need them; enclosures would allow podcast output |
| Script version history, "Generate script with LLM" | Comparing or rolling back scripts; editor assistance |
| External script delete, run history, feed create, edit and delete, stats, token self-check | External clients need more management or inspection without the UI |
| More expiry presets or a custom date in the UI | 1 hour, 1 day and no expiry are insufficient |
| MCP at `/external/mcp` with Streamable HTTP and the same tokens | Clients without a shell need to manage Moonfeed |
| OAuth 2.1 for MCP | A client only supports OAuth for remote MCP servers |
| Permission scopes and per-resource tokens | Tokens are shared with less trusted systems |
| Changing a token’s name or expiry | Rotating by create and delete becomes inconvenient |
| External settings changes | An external system needs to configure LLM or Browserless safely without exposing stored keys |
| CORS | A browser app on another origin calls the API |
| In-process rate limiting for failed bearer attempts | No proxy or firewall can rate limit |
