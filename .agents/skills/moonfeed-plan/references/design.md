# Moonfeed Detailed Design (v1.0)

Dec 2, 2026 · Refines [core.feature](core.feature) (core business rules) and [feed-moon.md](feed-moon.md) (specification). Replaces the per-feed job design; the previous implementation is deleted and rewritten.

This document only says how things are built. Business rules come from core.feature first, then the specification; on conflict, fix the rules first, then this document.

## 1. Scope and constraints

- Single instance, single process. Concurrency relies on in-process synchronization and SQLite's single writer. On startup the process takes a `flock` on `DATA_DIR/moonfeed.lock` so a second instance cannot start by mistake.
- Output: one statically linked Go binary (`CGO_ENABLED=0`) plus the SQLite files in `DATA_DIR`.
- Code follows `.golangci.yml` (functions at most 40 lines, cognitive complexity at most 10) and `web/biome.json` (functions at most 40 lines, files at most 300 lines): split packages by responsibility and keep functions short.
- All languages and dependencies use the latest stable versions. `go.mod` has no `toolchain` line; run `go get -u ./...` and `pnpm up --latest` before each milestone.
- Business validation lives in code; the database only enforces integrity (primary keys, NOT NULL, foreign keys, uniqueness).
- **Keep it simple, fail fast.** The design guarantees that stored data is never wrong and that normal operation keeps working; it does not add code paths for rare corner cases. Database errors are not handled or retried: background work (scheduler, run finalization) logs the error and exits the process non-zero, HTTP handlers return 500. An operator fixes the cause and restarts; startup recovery (section 11) brings run state back.

## 2. Version baseline (checked 2026-12-01)

| Item | Version | Notes |
| --- | --- | --- |
| Go | 1.27 | devenv uses `pkgs.go_1_27`; `go.mod` says `go 1.27` |
| golangci-lint | v2 latest | Go tool declared in `go.mod`, run with `go tool golangci-lint` |
| github.com/arnodel/golua | v0.4.1 | Lua 5.5 |
| modernc.org/sqlite | latest | Pure Go |
| github.com/pressly/goose/v3 | latest | Go migrations |
| github.com/google/uuid | latest | UUID v7 via `NewV7` |
| github.com/mmcdole/gofeed | latest | RSS and Atom parsing |
| github.com/microcosm-cc/bluemonday | latest | HTML sanitizing |
| codeberg.org/readeck/go-readability/v2, github.com/PuerkitoBio/goquery, golang.org/x/net | latest | Fetch phase |
| solid-js, @solidjs/web, @solidjs/router, @solidjs/vite-plugin | 2.x / 3.x latest | |
| vite, typescript, vitest, happy-dom, @testing-library/dom | latest | |
| codemirror, @codemirror/legacy-modes | latest | Lua highlighting |
| tailwindcss, daisyui | 4.x, 5.x latest | Through `@tailwindcss/vite` |
| @playwright/test | equal to nixpkgs `playwright-driver` | End-to-end layer (section 16) |

## 3. Package layout

```
cmd/moonfeed/          main: config, lock, open DB, wiring, start, graceful shutdown
internal/config/       environment parsing and validation
internal/clock/        Clock interface (Real / Fake): Now, After
internal/ids/          NewID function (uuid.NewV7 by default), replaceable in tests
internal/apperr/       error codes shared by services and httpapi
internal/store/        open SQLite, permissions, migrations, transaction helpers; store/migrations
internal/netguard/     egress policy: private-range-rejecting dialer, redirect checks, http.Client factory
internal/fingerprint/  length-prefixed SHA-256 framing shared by fingerprints and ctx.hash
internal/model/        Feed and Item input types shared by upstream, sandbox and runner
internal/scriptdocs/   embedded Markdown for LLM-facing script docs
internal/settings/     settings model, defaults, validation, atomic snapshot, redaction
internal/upstream/     fetch one subscription, parse RSS/Atom, first N, fingerprints, dedupe
internal/webfetch/     ctx.fetch: direct requests through netguard, Browserless rendering, UTF-8 conversion
internal/luavalue/     Lua <-> Go value conversion and the cache JSON codec
internal/sandbox/      golua runtime: allowlisted environment, limits, ctx table, entry chunk, error classification
internal/rss/          return value validation, HTML sanitizing, RSS 2.0 rendering
internal/catalog/      subscriptions and scripts: CRUD, selections, syntax check on save
internal/cache/        per-script cache repository: lookup, insert with quota, mark and sweep
internal/llm/          LLM phase: OpenAI-compatible client and the daily token quota
internal/runner/       one execution: snapshot, host wiring, sandbox, validation, render, commit; real and trial modes
internal/scheduler/    due scripts, claim, global concurrency gate, restart recovery
internal/httpapi/      REST API, login, static assets, RSS route
internal/scenario/     in-process acceptance tests for core.feature (_test.go only; fast layer)
internal/luaprobe/     golua regression tests
web/                   SolidJS app; web/embed.go; web/test (Vitest); web/e2e (Playwright)
```

Dependencies are strictly one-way; `depguard` in `.golangci.yml` enforces the layers (lower layers never import higher ones, siblings never import each other):

1. foundation: `apperr`, `clock`, `config`, `ids`, `fingerprint`, `model`, `netguard`, `scriptdocs`, `store` (only `store` imports `store/migrations`)
2. `settings`, `luavalue`
3. `upstream`, `webfetch`, `sandbox`, `rss`, `catalog`, `cache`, `llm`
4. `runner`
5. `scheduler`
6. `httpapi`, wired by `cmd/moonfeed`

A consumer that needs a peer's behavior declares the narrow interface itself and `cmd/moonfeed` injects the implementation: for example `sandbox.Host` (implemented by `runner`), `catalog.Compiler` (syntax check, implemented by `sandbox`) and `catalog.FeedChecker` (one fetch on create or URL change, implemented by `upstream`). Types crossing layers live in `model` or `luavalue`. `sandbox` does not depend on `store`; it only knows the `Host` interface, so real runs and trial runs share one executor. In `web/src`, `api/` holds the request modules and wire types and imports no Solid or UI code.

## 4. Configuration (environment)

| Variable | Required | Notes |
| --- | --- | --- |
| `APP_PASSWORD` | yes | Admin password; the service refuses to start without it |
| `APP_URL` | yes | Public origin: output URLs, `Origin` checks, cookie `Secure` |
| `PORT` | no | Default 8080 |
| `DATA_DIR` | no | Default `.data`; created with mode 0700 |
| `SESSION_SECRET` | yes | 32-byte hex, session signing |
| `ALLOW_PRIVATE_NETWORK` | no | `true` disables private-range blocking (development and end-to-end tests) |

Matches `secretspec.toml`. Deployment docs recommend `GOMEMLIMIT` (for example 256MiB) as a process-wide memory backstop.

## 5. Database schema

### 5.1 Conventions

- Every table is `STRICT` and has a UUID v7 `TEXT` primary key `id` from the injected `NewID`. No `CHECK` constraints.
- Timestamps are `INTEGER` UTC Unix milliseconds in `*_at` columns.
- Data read and written as a whole and never queried is stored as JSON `TEXT`.
- Every connection sets `foreign_keys(1)`, `busy_timeout(5000)`, `synchronous(NORMAL)` through the modernc DSN; `journal_mode=WAL` on open; verify `PRAGMA foreign_keys` returns 1 before migrating. The write pool has exactly one connection; reads use a separate pool.
- Permissions: `umask(0077)` at startup; the database file is created with mode 0600 before opening.
- Forward-only Goose Go migrations: one numbered file per migration in `internal/store/migrations/` (raw SQL constant + `RunTx`), listed in order by `migrations.All()`. The rewrite starts again from migration 1.

### 5.2 Tables

| Table | Columns (besides `id`) | Notes |
| --- | --- | --- |
| `subscriptions` | `name`, `url`, `max_items`, `created_at`, `updated_at` | Configuration only |
| `scripts` | `name`, `code`, `interval_min`, `next_run_at` (nullable), `last_started_at` (nullable), `last_finished_at` (nullable), `last_status` (nullable), `last_error`, `last_logs`, `last_success_at` (nullable), `created_at`, `updated_at` | Configuration plus latest run state; `next_run_at` is null exactly while the script runs |
| `script_subscriptions` | `script_id` → scripts ON DELETE CASCADE, `subscription_id` → subscriptions ON DELETE CASCADE, `created_at` | UNIQUE(`script_id`, `subscription_id`) |
| `outputs` | `script_id` UNIQUE → scripts ON DELETE CASCADE, `xml`, `etag`, `built_at` | Rendered RSS of the latest successful run; absent row = 404 |
| `cache_entries` | `script_id` → scripts ON DELETE CASCADE, `key`, `value` (JSON), `size`, `last_run_id`, `created_at` | UNIQUE(`script_id`, `key`) |
| `settings` | `key` UNIQUE, `value` (JSON) | One row per setting key |
| `llm_usage` | `day` UNIQUE (`YYYY-MM-DD` UTC), `tokens` | LLM phase |
| `runs` | `script_id` → scripts ON DELETE CASCADE, `started_at`, `finished_at`, `status`, `error`, `logs` (JSON), `item_count` (nullable) | M4 run history: the newest 50 scheduled runs per script; `id` is the claim's run id. Migration 002 |

`last_status` is `succeeded` or `failed`; null before the first run. Configuration changes during a run are not detected: the run commits its own result and the next run uses the new configuration.

## 6. Upstream (internal/upstream)

- `Fetch(ctx, sub) (Feed, error)`: plain GET through the netguard client with the settings User-Agent; deadline `min(fetch timeout, run deadline)`; body capped at `max_body_bytes` (exceeding fails, no truncation); non-2xx fails.
- Parse with gofeed; only `rss` and `atom` feed types succeed (JSON Feed and unknown bodies fail). A valid feed with no items succeeds.
- Items: take the first `max_items` in document order, map fields, compute fingerprints, keep the first occurrence of each fingerprint.
- Field mapping uses gofeed's universal fields: `Description` (RSS `<description>`, Atom `<summary>`), `Content` (RSS `<content:encoded>`, Atom `<content>`), `Link`, `Title`, `PublishedParsed` else `UpdatedParsed`. gofeed cannot tell a missing element from an empty one, so both become nil (in the input and in the fingerprint).
- Errors name the subscription: `subscription "<name>": <reason>`.

**Framing (internal/fingerprint)**: for each value write `0x00` for nil, or `0x01`, an 8-byte big-endian length and the UTF-8 bytes; SHA-256 over the concatenation; lowercase hex. The fingerprint frames `title, description, content, link`. `ctx.hash` frames its arguments in order. Test vectors live in `fingerprint` tests.

## 7. Sandbox (internal/sandbox)

### 7.1 Runtime

- A golua Runtime cannot be shared across goroutines; every execution creates a new one.
- The global environment contains only `ctx`, `string`, `table`, `math`, `utf8` and the base allowlist: `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, `rawset`.
- Not exposed: `pcall`/`xpcall`, `setmetatable`/`getmetatable`, `print`, `collectgarbage`, `coroutine`, `_G`, `load`, `string.dump`.
- golua v0.4.1 panics when compilation fails after parsing under a memory limit, so compile outside the limited context (source capped at 256 KiB), then run inside it. Every execution recovers panics as failures. `luaprobe` keeps a test that fails once upstream fixes the bug.

### 7.2 Entry and result

- The chunk is named `script`, so errors read `script:12: ...`; the editor highlights the line.
- Run the chunk once; its first return value is the result. A missing return or a non-table is an invalid return value.
- Saving a script only compiles it (no execution).
- Resource limit errors are rewritten as "CPU step limit exceeded / memory limit exceeded / run deadline exceeded".
- The runner passes errors and logs through `Settings.Redact` (the Browserless token and LLM API key become `[redacted]`); errors are capped at 4 KiB.

### 7.3 Limits

| Limit | Value | Implementation |
| --- | --- | --- |
| CPU | 500,000,000 steps per execution | `HardLimits.Cpu` |
| VM memory | 128 MiB | `HardLimits.Memory`; host-created strings and tables call `RequireBytes` |
| Total time | settings `run_deadline_sec` | a context canceled by a timer from the injected `Clock` (fake time in tests), plus `HardLimits.Millis` |
| Log | 1000 lines / 256 KiB per execution | truncated with a marker |

golua only checks time while executing instructions, so every host call uses `deadline - now` as its own deadline.

### 7.4 Host interface

```go
type Host interface {
    Feeds(ctx context.Context) ([]model.Feed, error) // first call fetches, later calls reuse
    Cache(ctx context.Context, key string, compute func() (luavalue.Value, error)) (luavalue.Value, error)
    Log(line string)
    Now() int64
    Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) // implemented by webfetch
    LLM(ctx context.Context, req model.LLMRequest) (string, error) // quota via llm.Usage, call via llm.Client
}
```

`ctx.hash`, `ctx.extract` and `ctx.html.select` are pure and implemented inside `sandbox`; they need no host.

## 8. Values and cache

### 8.1 Value codec (internal/luavalue)

- Supported: nil (cache: not stored), boolean, integer, finite float, valid UTF-8 string, table.
- A table is an array when its keys are exactly `1..n`; a map when all keys are strings; `{}` is an empty array. Anything else (mixed keys, holes, non-string non-integer keys, cycles, functions, userdata) is an error naming the path, for example `cache value .items[3]: sparse array`.
- JSON encoding keeps integers and floats apart: integers as plain JSON integers; floats always contain `.` or an exponent (`1.0`, `1e300`). Decoding uses `json.Decoder.UseNumber`, so 64-bit integers round-trip exactly and floats stay floats.
- Map keys must be valid UTF-8. Nesting depth is capped at 64; cycles are detected on the active path.
- Encoding writes into a buffer capped at a byte budget (`max_entry_bytes` for cache values) and stops as soon as it is exceeded, so no value can blow up host memory.

### 8.2 Cache (internal/cache)

- `Lookup(ctx, scriptID, key) (json, found, error)`.
- `Insert(ctx, scriptID, key, json, runID) (stored bool)`: one short write transaction checks `max_entries` and `max_total_bytes`; over a limit returns `stored=false`. The insert selects from `scripts` (`INSERT ... SELECT ... FROM scripts WHERE id = ?`), so after the script is deleted it inserts nothing instead of failing a foreign key.
- `MarkAndSweep(tx, scriptID, runID, touchedKeys)`: inside the publishing transaction, set `last_run_id = runID` for touched keys (batched), then delete the script's entries whose `last_run_id != runID`.
- Runner side: a miss calls `fn` and encodes its value (8.1). Unsupported values raise a Lua error. A value over `max_entry_bytes`, or one `Insert` rejects, is returned as the original Lua value and not stored. Otherwise the runner returns the decoded stored JSON, so hits and misses return identical values. The runner keeps the set of touched keys in memory; entries written by this run are inserted with its `runID` already.
- Values returned to Lua are host allocations and count against the VM memory limit through `RequireBytes`; stored entries do not.
- Trial mode: lookups read the store; values that encode within `max_entry_bytes` are memoized in a trial-local map, larger ones are returned without memoizing. Nothing is inserted or marked.

## 9. Runner (internal/runner)

One function serves real runs and trial runs; mode decides publication.

1. **Input**: real runs receive the code and selected subscriptions (ordered by `created_at, id`) from the scheduler's claim (section 11). Trial mode reads the subscriptions named in the request in one read transaction.
2. **Execute** under the run deadline with a `Host` whose `Feeds` lazily fetches all subscriptions concurrently (at most 4 at a time); the first failure cancels the rest and is returned as a Lua error. The decoded input is bounded by `max_input_bytes`.
3. **Validate and render** with `rss` (section 10).
4. **Finalize** (real mode), one write transaction on a context independent of the run deadline:
   - Success: update the `scripts` row (`last_status = succeeded`, `last_success_at`, clear `last_error`, `last_logs`), upsert `outputs` with `INSERT ... SELECT ... FROM scripts WHERE id = ?`, `cache.MarkAndSweep`, then the common finish.
   - Failure (fetch, Lua, limits, validation, rendering): update `last_status = failed`, `last_error`, `last_logs`, then the common finish. Output and cache entries stay.
   - Common finish: `last_finished_at = now`, `next_run_at = now + interval` (the interval read at this moment), then `runner.RecordRun`: insert the run (`INSERT ... SELECT ... FROM scripts`, so nothing for a deleted script; `item_count` only on success) and delete the script's runs beyond the newest 50 (ordered by `started_at, id`).
   - If the script was deleted during the run, every statement matches no row and the transaction writes nothing; no check is needed. A database error here is fatal (section 1).
5. Shutdown cancels runs without finalizing them; startup recovery marks them failed.

Trial mode returns `{ok, error, logs, feed, xml, elapsed_ms}`. It never saves the draft, run state, output or cache; LLM usage is still recorded (section 12).

## 10. Validation and RSS (internal/rss)

**Validation** of the result table:

- Channel keys exactly `title`, `link`, `description`, `items`; item keys exactly `guid`, `title`, `link`, `description`, `pubDate`. Unknown keys, missing keys or wrong types fail.
- Strings must be valid UTF-8. `guid` non-empty, unique, and free of XML-forbidden characters. `pubDate` an integer whose UTC year is within 1–9999 (pre-1970 dates are valid).
- `items` must be an array per 8.1 (`{}` is empty).
- Errors name the path: `items[3].pubDate: expected integer milliseconds`.

**Rendering**:

- RSS 2.0 with the `atom` namespace; `atom:link rel="self"` to the output URL; `lastBuildDate` = commit time.
- Text fields have XML-forbidden characters removed and are escaped by `encoding/xml`. `description` is sanitized with a bluemonday UGC policy first.
- `guid isPermaLink="false"`; `pubDate` RFC 1123Z.
- The rendered document is capped at `max_output_bytes`; exceeding fails the run.
- `etag` = hex SHA-256 of the XML.

**Route** `GET /rss/{script_id}.xml`: no login; 404 when the script or its `outputs` row is missing; `ETag` with 304 support; `Cache-Control: max-age=300`; `Content-Type: application/rss+xml; charset=utf-8`.

## 11. Scheduler (internal/scheduler)

- The next run time is written only when a run finishes: `next_run_at = last_finished_at + interval`. While a script runs, `next_run_at` is null, so nothing is scheduled and nothing can pile up.
- Creating a script sets `next_run_at = now`, so it runs at the next poll. Changing the interval of an idle script sets `next_run_at = max(now, last_finished_at + new interval)` (or `now` if it never finished); a running script picks up the new interval when it finishes.
- One polling loop: every 5 minutes (a code constant, driven by `Clock`) it selects scripts with `next_run_at <= now` and starts each. A run may start up to one poll late; schedules are not exact.
- Starting a due script: acquire a slot in the global gate (a semaphore of size `concurrency`, default 2, shared with trial runs; a changed size applies after restart), then one write transaction claims it with `UPDATE scripts SET next_run_at = NULL, last_started_at = now WHERE id = ? AND next_run_at <= now` and reads the code and selected subscriptions. If the update matches no row (deleted or edited meanwhile), release the slot and skip. Execution runs outside the transaction.
- Restart recovery on startup, in one transaction: every script with `next_run_at IS NULL` (and a start) was interrupted; write `last_status = failed`, `last_error = "interrupted by restart"`, `last_logs = []`, the common finish with `now` (section 9), and a failed run record with a new id from `last_started_at` to `now`.
- Graceful shutdown: stop starting runs, cancel the parent context, wait at most 10 seconds.

## 12. Injected functions

Ordinary failures return `nil, err` (a string); wrong argument types raise a Lua error.

| Function | Rule |
| --- | --- |
| `ctx.feeds()` | Returns a fresh Lua table each call built from the cached Go result; raises the fetch error on failure |
| `ctx.cache(key, fn)` | `key` non-empty string ≤ 1 KiB; section 8 |
| `ctx.hash(...)` | Arguments must be strings or nil |
| `ctx.now()` | `Clock.Now()` in UTC milliseconds |
| `ctx.log(...)` | `tostring` each argument, join with spaces |

**Fetch phase** (`ctx.fetch`, `ctx.extract`, `ctx.html.select`):

- `ctx.fetch`: options `method` (GET/POST/HEAD), `headers` (string map; the settings User-Agent unless overridden), `body`, `timeout` (positive seconds, default `fetch_timeout_sec`, always within the run deadline), `browser`; unknown options or wrong types raise. At most 5 redirects, each checked by netguard; the body is capped at `max_body_bytes` (exceeding returns `nil, err`); non-2xx is returned normally; `headers` are lowercase names with repeated values joined by `, `. Textual bodies (`text/*`, JSON, XML, JavaScript; sniffed when the type is missing) are converted to UTF-8 with `x/net/html/charset` (header, BOM, HTML meta); other bodies stay raw.
- `browser = true`: GET without a body only; `nil, "browserless not configured"` without an endpoint. The target host is resolved and checked against the netguard deny list (skipped with `ALLOW_PRIVATE_NETWORK`), then `POST {endpoint}/content` with `{url, setExtraHTTPHeaders}` and `Authorization: Bearer <token>` (keeps the token out of URLs and errors). A non-2xx from Browserless is `nil, err`; `status` and `url` come from `X-Response-Code` / `X-Response-URL`, `headers` holds only `content-type`. Redirects and subresources loaded inside Browserless are outside Moonfeed's control.
- `ctx.extract(html, base_url)`: readeck/go-readability; `content` sanitized with the bluemonday UGC policy, `text` trimmed, `title`/`byline` nil when empty; `nil, "no readable content found"` without an article.
- `ctx.html.select(html, css)`: cascadia compile (invalid selector is `nil, err`) and goquery; at most 1000 elements, each `{text, html (inner), attrs}`.
- No per-run call limit; the run deadline bounds them.

**LLM phase** (`ctx.llm`, package `llm`):

- Options `system`, `model`, `max_tokens` (positive integer), `json`; unknown options or wrong types raise.
- `nil, "llm not configured"` without base URL, key, or a model (from opts or settings).
- `POST {base}/chat/completions` with a plain client and `Authorization: Bearer <key>`; `messages = [system?, user]`; `max_tokens` = opts value capped at `llm_max_tokens_cap`, else `llm_default_max_tokens`; timeout `llm_timeout_sec` within the run deadline; reply capped at 8 MiB. Non-2xx is `nil, "llm returned HTTP <code>[: <error.message>]"`.
- `json = true` adds `response_format: {"type":"json_object"}`; the sandbox strips a code fence and decodes with the `luavalue` JSON codec (`nil, "invalid JSON reply: ..."` on failure).
- Daily quota (`llm.Usage`, wired through the runner host so database errors stay fatal): before the call, if `llm_daily_token_limit > 0` and today's UTC tokens ≥ limit, return `nil, "daily token limit exceeded"`. After every answered call, add the reported `prompt_tokens + completion_tokens` with an upsert in its own short transaction on a non-cancelable context, in real and trial runs alike, even when the reply is unusable or the run later fails. Calls in flight are not counted against the check, so a day may overshoot.
- `GET /api/stats` reports `llm: {tokens_today, daily_limit}`.

**netguard**: `net.Dialer.Control` checks the dialed IP (covering redirects and DNS rebinding); rejects loopback, RFC 1918, `fc00::/7`, link-local, `100.64.0.0/10`, `0.0.0.0/8`, unspecified, multicast, broadcast, documentation ranges and IPv4-mapped forms; `Transport.Proxy = nil`; `ALLOW_PRIVATE_NETWORK=true` disables the deny list. Used by subscription fetches, the create-subscription check and `ctx.fetch`; the LLM and Browserless endpoints use a plain client.

## 13. HTTP API (internal/httpapi)

### 13.1 Authentication and security

- `POST /api/login {password}`: sha256 both sides, `subtle.ConstantTimeCompare`; signed cookie (`HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` over https, 30 days). Login failures are rate limited (10 per minute).
- CSRF: mutating requests must be `Content-Type: application/json`; an `Origin` header must equal `APP_URL`.
- `/api/*` except `/api/login` needs a session; `/rss/*`, `/healthz` and static assets do not.
- Headers: `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`; admin CSP `default-src 'self'; frame-src 'self'; img-src * data:`.

### 13.2 Routes

| Method and path | Purpose |
| --- | --- |
| `POST /api/login`, `POST /api/logout`, `GET /api/session` | Session |
| `GET /api/subscriptions`, `POST /api/subscriptions` | List (with `used_by` script names); create: fetch once, reject with the reason on failure, default `name` to the upstream title |
| `GET/PATCH/DELETE /api/subscriptions/{id}` | Detail (with `used_by`); edit name, URL, `max_items` (URL change re-checks with one fetch); delete |
| `GET /api/stats` | Home page counts: scripts total / succeeded / failed, subscriptions, running; today's LLM tokens and limit from M3 |
| `GET /api/scripts`, `POST /api/scripts` | List (status, last run, last error, output URL); create |
| `GET /api/scripts/{id}/runs`, `GET /api/scripts/{id}/runs/{run_id}` | Run history newest first (no logs; 404 for an unknown script); one run with `logs` |
| `GET/PATCH/DELETE /api/scripts/{id}` | Detail with `last_logs`; edit name, code (compiled first; syntax errors return their line), interval, `subscription_ids`; delete |
| `POST /api/trial {script_id?, code, subscription_ids}` | Trial run; `script_id` selects whose cache is read (none for an unsaved script) |
| `GET/PUT /api/settings` | Settings (key and token masked) |
| `GET /api/script-docs` | Embedded Markdown for LLMs: script shape, `ctx` functions, input and return value, sandbox rules, an example |
| `GET /rss/{id}.xml` | Output |
| `GET /healthz` | Health check |
| `GET /*` | SPA assets; unknown paths return `index.html` |

Errors use `{ "error": { "code": "validation", "message": "...", "field": "url" } }`.

**Timeouts and limits**: request bodies are capped at 1 MiB (script code at 256 KiB); headers at 64 KiB. Handlers use the request context, so a client disconnect cancels the work.

- The trial route has no server write timeout; the run deadline bounds it, and closing the page cancels it.
- Subscription create and URL edit are bounded by `fetch_timeout_sec`.
- Other routes: 30 seconds.

### 13.3 Settings

Masks show only the last 4 characters (`••••abcd`; secrets of 8 characters or fewer show only `••••`). In `PUT`, an omitted or `null` key/token means unchanged and an empty string means cleared. The settings service keeps an atomic snapshot.

| Group | Key | Default | Validation |
| --- | --- | --- | --- |
| Global | `concurrency` | 2 | 1–8 |
| | `min_interval_min` | 15 | ≥ 1 |
| | `default_interval_min` | 60 | ≥ minimum |
| | `default_max_items` | 20 | 1–500 |
| | `run_deadline_sec` | 600 | 30–3600 |
| | `max_input_bytes` / `max_output_bytes` | 32 MiB / 8 MiB | 1–256 MiB |
| Fetching | `user_agent` | `Moonfeed/<version>` | non-empty |
| | `fetch_timeout_sec` | 30 | 1–300 |
| | `max_body_bytes` | 5 MiB | 64 KiB–50 MiB |
| Cache | `max_entry_bytes` / `max_entries` / `max_total_bytes` | 1 MiB / 10,000 / 100 MiB | positive |
| Browserless (fetch phase) | `endpoint` / `token` | empty | http(s) URL without query or fragment / no control characters |
| LLM (LLM phase) | `llm_base_url` / `llm_api_key` / `llm_model` | empty | http(s) URL / no control characters / — |
| | `llm_timeout_sec` | 120 | 5–600 |
| | `llm_default_max_tokens` / `llm_max_tokens_cap` | 1024 / 8192 | 1–65536, default ≤ cap |
| | `llm_daily_token_limit` | 0 (unlimited) | ≥ 0 |

## 14. Frontend (web/)

### 14.1 Project

- Vite + `@solidjs/vite-plugin` + TypeScript + `solid-js`/`@solidjs/web` 2 + `@solidjs/router` 2; Tailwind CSS 4 + daisyUI 5 with minimal custom CSS.
- zh/en message catalogs as typed objects with identical keys; browser language by default, switchable and remembered in localStorage. Server errors stay English; the UI translates by `error.code`.
- Vite on 5173 proxies `/api` and `/rss` to 8080. Builds to `web/dist`, embedded by `web/embed.go`.

### 14.2 Pages

| Route | Content |
| --- | --- |
| `/login` | Password login |
| `/` | Stat cards, then the script list. Cards: scripts (total, last run succeeded, last run failed; the failed count filters the list), subscriptions, running now, and from M3 today's LLM tokens / daily limit. List: name, status badge, last run and last success time, last error, copy output URL; create |
| `/scripts/new`, `/scripts/:id` | Script page (below) |
| `/subscriptions` | Subscription list with `used_by`; add and edit in a modal (URL, name, N); delete with a confirmation listing affected scripts and noting outputs change only after their next successful run |
| `/settings` | Settings |

The shell has a sidebar (a modal menu on small screens) with language, light/dark/system theme and logout; success feedback uses toasts.

**Script page**: header with name, status, output URL and last error; a settings panel (name, interval, subscription multi-select, delete); CodeMirror (Lua highlighting, error line highlighting, draft autosaved to localStorage with an "unsaved draft" notice, Ctrl/⌘+S saves); the injected function docs from `GET /api/script-docs` with a **Copy** button; **Trial run** runs the editor's draft with the panel's current selection and shows the item list (title; link clickable only when it parses as an http(s) URL, otherwise plain text; pubDate; description previewed in `<iframe sandbox srcdoc>` without `allow-scripts` or `allow-same-origin`), the raw XML, logs and errors rendered as text; latest real run logs are shown under the editor.

### 14.3 Requests

A thin `api.ts`: one error format, redirect to login on 401. Page data uses Solid 2's async primitives; no state management library.

## 15. Testing

Two layers. Put each behavior in the cheapest layer that proves it: rules, edge cases, races and error mapping stay in fast tests; an end-to-end test covers only a user journey across the SPA, HTTP API, runner and SQLite that fast tests cannot connect.

### 15.1 Fast tests (`devenv shell -- tests`)

Run during development and by CI on every push. Go runs `go test -race -timeout=30s ./...`; the frontend runs Vitest.

- **Go isolation**: no disk, network, sockets, external services or real time. Inject `Clock`, `NewID`, the HTTP transport (fake `http.RoundTripper` serving upstream feeds and LLM replies) and in-memory SQLite; wait on fake ticks or channel signals.
- **In-memory SQLite**: each test opens a uniquely named shared in-memory database (memdb VFS) used by both the read and write pools, and keeps one connection open for the test's lifetime. Restart recovery is tested by building a new service on the same live database.
- **Time**: run deadlines and scheduler waits come from the fake `Clock`, never from `context.WithDeadline` on wall time.
- **Concurrency**: where a test needs an ordering (for example a script deleted during a run), it uses channel barriers in fakes, not sleeps.
- **Frontend isolation**: behaviour tests in `web/test/` render the whole app with happy-dom and Testing Library, with the `src/api/` modules mocked in `web/test/setup.ts`; no real browser.

| Area | Content | Method |
| --- | --- | --- |
| Unit | fingerprint framing vectors, upstream mapping and first-N dedupe, value codec round trips and rejections, return value validation, sanitizing, XML character handling, netguard IP table, RSS golden files | table-driven |
| Store | cascades, cache quota, mark and sweep, finalize after the script was deleted leaves no rows, restart recovery | in-memory SQLite |
| Sandbox | allowlist and Lua 5.5 behaviour (`luaprobe`), limit classification, error line numbers, entry chunk return | golua |
| Scenarios | every core.feature scenario, including scheduling, publication and cache sweep | `internal/scenario`: Fake Clock, fake `NewID`, fake upstream transport, gofeed parses the output as a reader would |
| Host functions | fetch, Browserless, encoding (`webfetch`); extract, select (`sandbox`); LLM, daily quota (M3) | fake `http.RoundTripper`; IP-literal targets, no DNS |
| Frontend | lint, `tsc`, login, script list, script page and trial UI, subscriptions, settings, preferences | Vitest + happy-dom |

### 15.2 End-to-end tests (`devenv --profile e2e shell -- e2e`)

- Opt-in devenv profile: the default shell never downloads a browser and has no `e2e` command. The profile sets `PLAYWRIGHT_BROWSERS_PATH` to nixpkgs' `playwright-driver` browsers (headless Chromium only), `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1` and `PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true`. `@playwright/test` in `web/package.json` must equal `pkgs.playwright-driver.version`; bump it after `devenv update`.
- The `e2e` script creates a temporary directory, builds `web/dist` and the binary into it (or uses a prebuilt `E2E_MOONFEED_BIN`), and runs `pnpm --dir web exec playwright test` with `E2E_MOONFEED_BIN` and `E2E_DATA_DIR`. Extra arguments go to Playwright.
- Playwright starts the binary (temporary disk database, `ALLOW_PRIVATE_NETWORK=true`) and `web/e2e/fixtures/server.ts`, a local site serving RSS and Atom feeds; tests never reach the internet. Ports, password and the stored session live in `web/e2e/env.ts`; a `setup` project signs in through the API.
- Tests share one server and database and run serially, so each spec creates its own subscriptions and scripts and asserts only on them. Playwright sets `locale: 'zh-CN'`; select elements by role and accessible name with the `zh-CN` copy, and name each test after the core.feature scenario it covers.
- Journeys: sign in; add a subscription (success and an unreachable URL); create a script selecting two subscriptions, trial-run it and see the items and logs, then an invalid return value with its field path; save with a syntax error and see its line; delete a subscription used by a script and see the confirmation; the output URL of a script whose code always fails returns 404. Scheduled runs and publication are covered by the scenario tests, not end to end.
- CI (when implemented): an `e2e` workflow on non-draft pull requests, on `main` and on demand; failures upload the Playwright report and traces.

## 16. Milestones

Every milestone ends with `devenv shell -- check` and `devenv shell -- tests` passing; from M1 on, also `devenv --profile e2e shell -- e2e`.

- **M1 Core business**: delete the previous implementation; config, clock, ids, store, netguard, fingerprint, settings, upstream, luavalue, sandbox (`ctx.feeds`, `ctx.cache`, `ctx.hash`, `ctx.now`, `ctx.log`), rss, catalog, cache, runner, scheduler, httpapi, script docs; frontend login, script list, script page, subscriptions, settings, zh/en; the e2e profile, Playwright setup and fixture server. Acceptance: every core.feature scenario in `internal/scenario` and the end-to-end journeys.
- **M2 Fetch**: `ctx.fetch` (encoding, egress policy, Browserless), `ctx.extract`, `ctx.html.select`, Browserless settings, redaction.
- **M3 LLM**: LLM settings, `ctx.llm` (with json), daily token quota.
- **M4 Finish**: run history (`runs` table, newest 50 scheduled runs per script, trial runs excluded) shown on the script page with per-run logs loaded on expand; deployment docs in the README (reverse proxy, `GOMEMLIMIT`, permissions, backups, restarts).

## 17. Risks

| Risk | Mitigation |
| --- | --- |
| golua is alpha | `luaprobe` regression tests; `GOMEMLIMIT` backstop; strict allowlist; compile outside limits and recover panics |
| Large host allocations escape VM memory accounting | `RequireBytes` for fetched bodies and built tables; input and output caps |
| Several scripts fetching the same subscription | single user, low volume; coalescing is deferred |
| Long trial runs hold an HTTP request open | single user; disconnect cancels; deadline bounds it |
| Browserless loads redirects and subresources outside netguard | only the submitted target URL is checked; documented in the settings page |
| A run that keeps failing keeps an old output online | the script list shows the failure prominently |
| Some OpenAI-compatible services reject `response_format` | clear error; the script degrades |
