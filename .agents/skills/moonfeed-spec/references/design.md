# Moonfeed Detailed Design

Refines [core.feature](core.feature) (core business rules) and [feed-moon.md](feed-moon.md) (specification) and describes the implemented system.

This document only says how things are built. Business rules come from core.feature first, then the specification; on conflict, fix the rules first, then this document.

## 1. Scope and constraints

- Single service instance with one child process per run. Service concurrency relies on in-process synchronization and SQLite's single writer. On startup the service takes a `flock` on `DATA_DIR/moonfeed.lock` so a second instance cannot start by mistake.
- Output: one statically linked Go binary (`CGO_ENABLED=0`) plus the SQLite files in `DATA_DIR`.
- Code follows `.golangci.yml` (functions at most 40 lines, cognitive complexity at most 10) and `web/biome.json` (functions at most 40 lines, files at most 300 lines): split packages by responsibility and keep functions short.
- All languages and dependencies use the latest stable versions. `go.mod` has no `toolchain` line; update with `go get -u ./...` and `pnpm up --latest`.
- Business validation lives in code; the database only enforces integrity (primary keys, NOT NULL, foreign keys, uniqueness).
- **Keep it simple, fail fast.** The design guarantees that stored data is never wrong and that normal operation keeps working; it does not add code paths for rare corner cases. Expected conditions (missing rows, a script deleted during its run, values too large for SQLite) are handled with guarded SQL, row counts and result values, not as database errors. Unexpected database errors (disk, I/O, corruption, or a bug) are fatal to background work (scheduler, run finalization), which logs the error and exits the process non-zero; HTTP handlers return 500 for that request only. An operator fixes the cause and restarts; startup recovery (section 11) brings run state back.

## 2. Version baseline (checked 2026-12-01)

| Item | Version | Notes |
| --- | --- | --- |
| Go | 1.27 | `go.mod` sets the exact minimum patch version (`go 1.27.5`); devenv provides the nixpkgs default Go and sets `GOTOOLCHAIN=auto`, so `go` downloads a newer toolchain when nixpkgs is behind |
| golangci-lint | v2 latest | Go tool declared in `go.mod`, run with `go tool golangci-lint` |
| govulncheck | latest | Go tool declared in `go.mod`; `.github/workflows/govulncheck.yml` runs it on pull requests, pushes to main and weekly |
| github.com/arnodel/golua | v0.4.1 | Lua 5.5 |
| modernc.org/sqlite | latest | Pure Go |
| github.com/pressly/goose/v3 | latest | Initial Go schema |
| github.com/google/uuid | latest | UUID v7 via `NewV7` |
| github.com/mmcdole/gofeed | latest | RSS and Atom parsing |
| github.com/microcosm-cc/bluemonday | latest | HTML sanitizing |
| codeberg.org/readeck/go-readability/v2, github.com/andybalholm/cascadia, golang.org/x/net | latest | `ctx.http.fetch`, `ctx.http.unblock`, `ctx.html.extract`, `ctx.html.select` |
| solid-js, @solidjs/web, @solidjs/router, @solidjs/vite-plugin | 2.x / 3.x latest | |
| vite, typescript, vitest, happy-dom, @testing-library/dom | latest | |
| codemirror, @codemirror/legacy-modes | latest | Lua highlighting |
| tailwindcss, daisyui | 4.x, 5.x latest | Through `@tailwindcss/vite` |
| @playwright/test | equal to nixpkgs `playwright-driver` | End-to-end layer (section 15) |

## 3. Package layout

```
cmd/moonfeed/          main: service config, lock, open DB, wiring and shutdown; worker subcommand
internal/config/       environment parsing and validation
internal/clock/        Clock interface (Real / Fake): Now, After
internal/ids/          NewID function (uuid.NewV7 by default), replaceable in tests
internal/apperr/       error codes shared by services and httpapi
internal/store/        open SQLite, permissions, migrations, transaction helpers; store/migrations
internal/netguard/     egress policy: private-range-rejecting dialer, redirect checks, http.Client factory
internal/fingerprint/  length-prefixed SHA-256 framing shared by item IDs and ctx.hash
internal/model/        Feed configuration, FeedData and Item input types shared by upstream, sandbox and runner
internal/scriptdocs/   embedded Markdown for LLM-facing script docs
internal/apidocs/      embedded Markdown for the external API agent skill
internal/settings/     settings model, defaults, validation, atomic snapshot, redaction
internal/upstream/     fetch one feed, parse RSS/Atom, first N, item IDs, dedupe
internal/webfetch/     ctx.http.fetch (direct requests through netguard, UTF-8 conversion), ctx.http.unblock
internal/luavalue/     Lua <-> Go value conversion and the cache JSON codec
internal/sandbox/      golua runtime: allowlisted environment, limits, ctx table, entry chunk, error classification
internal/rss/          return value validation, HTML sanitizing, RSS 2.0 rendering
internal/catalog/      feeds and scripts: CRUD, selections, syntax check on save
internal/apitoken/     generate, validate, store and authenticate API tokens
internal/cache/        per-script cache repository: lookup, insert with quota, mark and sweep
internal/llm/          ctx.llm.generate (OpenAI-compatible chat) and ctx.llm.decide (native System One) clients, per-call logging and the daily token quota
internal/worker/       start and supervise one child per run, pipe protocol, worker host, validation, RSS rendering and memory watchdog
internal/runner/       execution snapshot, parent host, worker client, scheduled publication and trial responses
internal/scheduler/    due scripts, claim, global concurrency gate, restart recovery
internal/httpapi/      internal and external APIs, login, RSS outputs and SPA
internal/scenario/     in-process acceptance tests for core.feature (_test.go only; fast layer)
internal/luaprobe/     golua regression tests
web/                   SolidJS app; web/embed.go; web/test (Vitest); web/e2e (Playwright)
```

Dependencies are strictly one-way; `depguard` in `.golangci.yml` enforces the layers (lower layers never import higher ones, siblings never import each other):

1. foundation: `apidocs`, `apperr`, `clock`, `config`, `ids`, `fingerprint`, `model`, `netguard`, `scriptdocs`, `store` (only `store` imports `store/migrations`)
2. `settings`, `luavalue`
3. `apitoken`, `upstream`, `webfetch`, `sandbox`, `rss`, `catalog`, `cache`, `llm`
4. `worker` (imports `clock`, `model`, `netguard`, `settings`, `luavalue`, `upstream`, `webfetch`, `sandbox` and `rss`)
5. `runner`
6. `scheduler`
7. `httpapi`, wired by `cmd/moonfeed`

A consumer that needs a peer's behavior declares the narrow interface itself and `cmd/moonfeed` injects the implementation: for example `sandbox.Host` (implemented by the worker’s child host), `worker.ParentHost` (implemented by `runner`), `runner.Engine` (implemented by `worker.Client`), `catalog.Service.Compiler` (a syntax-check function, `sandbox.Check`) and `catalog.FeedChecker` (one fetch on create or URL change, implemented by `upstream`). Types crossing layers live in `model` or `luavalue`. `sandbox` does not depend on `store`; it only knows the `Host` interface, so real runs and trial runs share one executor. In `web/src`, `api/` holds the request modules and wire types and imports no Solid or UI code.

The composition root injects `apitoken.Service` through the token interface declared in `httpapi` and builds one `http.Server` with `httpapi.New(deps)`. The server binds all interfaces at `PORT`. A bind or serving failure stops the process. Graceful shutdown closes the server.

## 4. Configuration (environment)

| Variable | Required | Notes |
| --- | --- | --- |
| `APP_PASSWORD` | yes | Admin password; the service refuses to start without it |
| `APP_URL` | yes | Single public origin for the UI, APIs, output URLs and RSS self links. Used for `Origin` checks and cookie `Secure` |
| `PORT` | no | Port on all interfaces, 1–65535. Defaults to `8080` |
| `DATA_DIR` | no | Default `.data`; created with mode 0700 |
| `SESSION_SECRET` | yes | 32-byte hex, session signing |
| `ALLOW_PRIVATE_NETWORK` | no | `true` disables private-range blocking (development and end-to-end tests) |

`APP_URL` must be an absolute HTTP(S) origin with at most a trailing slash. Paths, queries, fragments and credentials are invalid. Deployment docs recommend `GOMEMLIMIT` (for example 256MiB) as the service process’s Go soft memory limit. The worker starts with an empty environment (Windows passes only `SYSTEMROOT`) and reads no configuration or database.

## 5. Database schema

### 5.1 Conventions

- Every table is `STRICT` and has a UUID v7 `TEXT` primary key `id` from the injected `NewID`. No `CHECK` constraints.
- Timestamps are `INTEGER` UTC Unix milliseconds in `*_at` columns.
- Data read and written as a whole and never queried is stored as JSON `TEXT`.
- Every connection sets `foreign_keys(1)`, `busy_timeout(5000)`, `synchronous(NORMAL)` through the modernc DSN; `journal_mode=WAL` on open; verify `PRAGMA foreign_keys` returns 1 before migrating. The write pool has exactly one connection; reads use a separate pool.
- Permissions: `umask(0077)` at startup; the database file is created with mode 0600 before opening. Native Windows support is for development only, without a single-instance lock or file-permission hardening.
- Schema changes add a new numbered Goose Go migration in `internal/store/migrations/` (registered in `All()`); existing migrations are never edited and existing databases upgrade in place. `002_script_auth_required.go` adds `scripts.auth_required`. `003_api_tokens.go` adds `api_tokens`.

### 5.2 Tables

| Table | Columns (besides `id`) | Notes |
| --- | --- | --- |
| `feeds` | `name`, `url`, `max_items` (nullable), `created_at`, `updated_at` | Null `max_items` follows `default_max_items` |
| `scripts` | `name`, `code`, `status`, `auth_required` (INTEGER NOT NULL DEFAULT 0), `interval_min` (nullable), `timeout_sec` (nullable), `memory_mib` (nullable), `cache_mib` (nullable), `created_at`, `updated_at` | Status `active` or `paused`. Null interval and limit overrides follow the corresponding defaults |
| `script_feeds` | `script_id` → scripts ON DELETE CASCADE, `feed_id` → feeds ON DELETE CASCADE, `created_at` | UNIQUE(`script_id`, `feed_id`) |
| `jobs` | `script_id` UNIQUE → scripts ON DELETE CASCADE, `state`, `run_id` (nullable), `started_at` (nullable), `next_run_at` (nullable), `last_success_at` (nullable) | One job per script, with state `idle` or `running` |
| `runs` | `script_id` → scripts ON DELETE CASCADE, `started_at`, `finished_at`, `status`, `error`, `logs` (JSON), `item_count` (nullable) | Latest 50 scheduled runs per script. Status `succeeded` or `failed`. The row ID is the claimed run ID |
| `outputs` | `script_id` UNIQUE → scripts ON DELETE CASCADE, `xml`, `etag`, `built_at` | Latest successful rendered RSS. `built_at` is the finish time of the run that last changed the content. Absent row returns 404 for public or authorized requests |
| `cache_entries` | `script_id` → scripts ON DELETE CASCADE, `key`, `value` (JSON), `size_bytes`, `last_run_id`, `created_at` | UNIQUE(`script_id`, `key`) |
| `settings` | `key` UNIQUE, `value` (JSON) | One row per setting key |
| `llm_calls` | `script_id` (nullable) → scripts ON DELETE SET NULL, `model`, `status`, `error`, `input_tokens` (nullable), `output_tokens` (nullable), `called_at` | One row per dispatched call, with status `succeeded` or `failed` |
| `api_tokens` | `name`, `token_hash` UNIQUE, `hint`, `created_at`, `expires_at` (nullable), `last_used_at` (nullable) | SHA-256 hash and four-character hint. Plaintext is returned only on creation |

### 5.3 Job invariants and transitions

- Insert the script and its single job in one transaction. The job starts idle, with `next_run_at = now` for an active script and null for a paused script.
- A running job has a non-null `run_id` and `started_at`, and a null `next_run_at`. An idle job has null `run_id` and `started_at`. A non-null `next_run_at` requires an idle job for an active script.
- After updating a script in the same write transaction, clear `next_run_at` if it is paused. For an active idle job, resuming or changing the effective interval sets `next_run_at` to `max(now, lastFinished + effectiveInterval)`, or `now` if the script has never finished. Read the latest finish from `runs` ordered by `started_at DESC, id DESC` and compute the new time in Go. The effective interval is `coalesce(interval_min, default_interval_min)` at the time of the transition. A running job keeps its ownership and finishes using the current settings. A global default interval edit leaves existing due times in place.
- Run now (`catalog.Service.RunNow`) runs in one write transaction: `UPDATE jobs SET next_run_at = min(coalesce(next_run_at, now), now)` guarded by `script_id`, idle state and an existing active script. One row means success; an earlier due time is kept, so the due order stays stable. On zero rows, read the script status and job state in the same transaction: no script is `not_found`, a paused script or a running job is `conflict`. A later pause, interval edit, claim or finish applies its own rule to the new due time.
- Claim moves a due active idle job to running with a new `run_id`, a start time and a cleared due time. Finish checks ownership, returns the job to idle and schedules its next run only if the script is active. Restart recovery uses the same Finish path (sections 9 and 11).

## 6. Upstream (internal/upstream)

- `Fetch(ctx, feed model.Feed) (model.FeedData, error)`: plain GET through the netguard client with the settings User-Agent; deadline 30 seconds, bounded by the run deadline; body capped at 5 MiB (exceeding fails, no truncation); non-2xx fails.
- Parse with gofeed; only `rss` and `atom` feed types succeed (JSON Feed and unknown bodies fail). A valid feed with no items succeeds.
- Items: take the first `coalesce(max_items, default_max_items)` in document order (resolved in the snapshot transaction), map fields, compute item IDs, keep the first occurrence of each item ID.
- Field mapping uses gofeed's universal fields: `Description` (RSS `<description>`, Atom `<summary>`), `Content` (RSS `<content:encoded>`, Atom `<content>`), `Link`, `Title`, `PublishedParsed` else `UpdatedParsed`. gofeed cannot tell a missing element from an empty one, so both become nil (in the input and in the item ID).
- Errors name the feed: `feed "<name>": <reason>`.

**Framing (internal/fingerprint)**: for each value write `0x00` for nil, or `0x01`, an 8-byte big-endian length and the UTF-8 bytes; SHA-256 over the concatenation; lowercase hex. The item ID frames `feed id, title, description, content, link`. `ctx.hash` frames its arguments in order. Test vectors live in `fingerprint` tests.

## 7. Sandbox (internal/sandbox)

### 7.1 Runtime

- Each scheduled run or trial spawns `moonfeed worker` from the same binary (`os.Executable()`). The child creates a golua Runtime, executes one script and exits. A golua Runtime cannot be shared across goroutines. The parent reaps it before returning. The worker code is trusted, and the boundary isolates script resource use.
- The global environment contains only `ctx`, `string`, `table`, `math`, `utf8` and the base allowlist: `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, `rawset`.
- Not exposed: `pcall`/`xpcall`, `setmetatable`/`getmetatable`, `print`, `collectgarbage`, `coroutine`, `_G`, `load`, `string.dump`.
- golua v0.4.1 panics when compilation fails after parsing under a memory limit, so compile outside the limited context (source capped at 256 KiB), then run inside it. The sandbox recovers panics, including feed fetch panics re-raised on the Lua goroutine, as `internal script engine error` failures and preserves earlier logs. `luaprobe` keeps a test that fails once upstream fixes the bug.

### 7.2 Entry and result

- The chunk is named `script`, so errors read `script:12: ...`; the editor highlights the line.
- Run the chunk once; its first return value is the result. A missing return or a non-table is an invalid return value.
- Saving a script only compiles it (no execution).
- Resource limit errors are rewritten as "memory limit exceeded" or "run deadline exceeded".
- A worker crash, protocol failure or panic in a parent-side cache or LLM call reports `internal script engine error: worker failed` with a cause or exit status. The service logs the redacted worker stderr tail (up to 8 KiB, when available on the error). Only unexpected database errors in background work are fatal to the service.
- The runner redacts secrets in execution errors and logs via `Settings.Redact` (the Browserless token, LLM API key, decision API key and `rss_auth_password` become `[redacted]`). Validation and rendering errors retain their original text through the worker protocol and bypass redaction. The runner caps reported errors at 4 KiB.

### 7.3 Limits

| Limit | Value | Implementation |
| --- | --- | --- |
| VM memory | effective `memory_mib` (default 128 MiB) | `HardLimits.Memory` meters Lua allocations. Decoded feed text has a separate byte budget of the same size. CSS selection results are charged against the VM quota as they are produced, and value conversion uses the limit as a byte budget |
| Worker Go memory | soft limit = 2 × VM + 64 MiB, kill threshold = 2 × VM + 128 MiB | `debug.SetMemoryLimit` sets the soft limit. Two consecutive 10 ms samples of mapped, unreleased Go memory strictly above the kill threshold cause exit 86 (`memory limit exceeded`) |
| Rendered RSS | 4 × VM + 32 MiB | The worker refuses to send larger XML and reports `rendered RSS is too large to store`. SQLite applies its own limit when the parent stores the result |
| Total time | effective `timeout_sec` (default 600 seconds) | parent timer from the injected `Clock` cancels the context and kills the worker (`TerminateProcess` on Windows). The child uses the wall deadline, including `HardLimits.Millis` |
| Log | 1000 lines / 256 KiB per execution | truncated with a marker |

The default 128 MiB VM limit gives a 320 MiB soft limit and a 384 MiB kill threshold. Calibration (issue #1) budgets up to one VM limit for the Lua heap, about another for result encoding and rendering, and about 100 MiB of fixed host overhead for 5 MiB inputs. On one aarch64 vCPU, the 128 MiB large-result workload reached the soft limit, about 83% of the kill threshold, without a watchdog kill. The Go memory measurement includes garbage pending collection, and GC paced the workload. A single large allocation can exceed the kill threshold between samples.

Worker HTTP calls use the remaining run time. `ctx.sleep` also counts toward the run timeout and holds the execution-gate slot while waiting. The result waits for any in-flight parent cache or LLM call to finish.

### 7.4 Host interface

```go
type Host interface {
    Feeds(ctx context.Context) ([]model.FeedData, error) // first call fetches, later calls reuse
    CacheGet(ctx context.Context, key string) (data []byte, found bool, err error)
    CachePut(ctx context.Context, key string, data []byte) (stored bool, err error)
    Log(line string)
    Now() int64
    Sleep(ctx context.Context, d time.Duration) error
    Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) // implemented by webfetch
    LLM(ctx context.Context, req model.LLMRequest) (string, error) // quota and call log via llm.Usage, call via llm.Client
    Decide(ctx context.Context, req model.DecisionRequest) ([]byte, error) // same quota and call log; returns the raw answers object
}
```

`ctx.hash`, `ctx.json`, `ctx.time.parse`, `ctx.html.extract` and `ctx.html.select` execute in `sandbox` inside the worker. The child host handles feeds, page fetches (direct and Browserless) and the clock. For `Sleep` it waits on the injected `clock.After(d)` or returns the run context error on cancellation, including at the deadline. It proxies cache, LLM and decision calls to `worker.ParentHost` and streams log lines so those received by the service survive a kill.

The worker and parent exchange length-prefixed gob frames on stdin/stdout. The parent sends a Start frame with code, limits, deadline, selected feeds, the feed self URL, a flag requesting the validated channel for trials, the egress policy flag and a settings snapshot with the LLM and decision API keys and the RSS credentials removed. The worker can have at most one outstanding Call, answered by a Reply. It sends Log frames during execution. On success, Done carries the XML byte length, item count and, for trials only, the validated channel. Exactly that many raw XML bytes follow Done. On failure, Done carries the error and has no trailer.

## 8. Values and cache

### 8.1 Value codec (internal/luavalue)

- Supported: nil (cache: not stored), boolean, integer, finite float, valid UTF-8 string, table.
- A table is an array when its keys are exactly `1..n`; a map when all keys are strings; `{}` is an empty array. Anything else (mixed keys, holes, non-string non-integer keys, cycles, functions, userdata) is an error naming the path, for example `cache value .items[3]: sparse array`.
- JSON encoding keeps integers and floats apart: integers as plain JSON integers; floats always contain `.` or an exponent (`1.0`, `1e300`). Decoding uses `json.Decoder.UseNumber`, so 64-bit integers round-trip exactly and floats stay floats.
- Map keys must be valid UTF-8. Nesting depth is capped at 64; cycles are detected on the active path.
- Lua-to-Go conversion uses the run’s VM memory limit as a byte budget to bound expansion for cache values and script return values.

### 8.2 Cache (internal/cache)

- `Lookup(ctx, scriptID, key)` returns the encoded JSON, whether it was found, and an error.
- `Insert(ctx, scriptID, runID, key, data, maxTotalBytes) (stored bool, err error)` uses one short write transaction. Sum `size_bytes` for the script excluding `key`. If the sum plus `len(data)` exceeds the effective `cache_mib` in bytes, return `false, nil`. The quota counts only bytes. The insert selects from `scripts`, so a deleted script inserts nothing.
- `MarkAndSweep(tx, scriptID, runID, touchedKeys)` runs inside the publishing transaction. Set `last_run_id = runID` for touched keys in batches, then delete the script’s entries whose `last_run_id != runID`.
- A miss calls `fn` and encodes its value (8.1). Unsupported values raise a Lua error. If conversion exceeds the VM memory budget, the total cache budget would be exceeded, or SQLite rejects the value as too large, the original Lua value is returned without storage and the scheduler continues. For a stored value, the sandbox returns the decoded JSON so hits and misses return identical values. The parent tracks touched keys in memory and writes new entries with the current run ID.
- A hit whose stored size exceeds the current memory limit raises a Lua error before decoding. Values returned to Lua count against VM memory through `RequireBytes`. Stored entries count toward the total cache quota.
- The parent reads the store and memoizes encoded misses in a trial-local map. Trials write and mark no stored entries.
- Management (`admin.go`): `List` returns the script's totals (count and bytes, ignoring the prefix) and one page ordered by key, filtered with `substr(key, 1, length(prefix)) = prefix` and paged by `key > after` (1–200 rows, default 100, `next_after` is the last key when more exist). `Get` returns one entry; values up to 1 MiB are indented with `json.Indent` (number literals kept exactly), larger values return the first 1 MiB of raw text cut at a UTF-8 boundary with `truncated: true`. `DeleteEntries` deletes the listed entries (at least one; the 1 MiB request body bounds the count below SQLite's variable limit) by ID scoped to the script in one statement and returns the count. Unknown scripts or entries of another script are 404. Deleting during a run needs no coordination: the run's mark misses the deleted row and a later write stores it again. Keys are listed as JSON strings, so a key that is not valid UTF-8 shows with replacement characters and may repeat or be skipped across pages (accepted; deletion uses IDs).

## 9. Runner (internal/runner)

Scheduled runs and trials share the executor. Scheduled runs publish through the job’s Finish path.

1. **Input**. Claim snapshots code, selected feeds (`created_at, id` order) and effective limits. The claim carries `ScriptID`, `RunID`, `Code`, `StartedAt`, `Feeds` and `Limits` (`Timeout`, `MemoryBytes`, `CacheBytes`). Null script overrides use the global defaults. A trial reads its requested feeds in one read transaction and uses its optional timeout and memory values or the global defaults. Trials can execute while the script is paused.
2. **Execute**. Use the effective run deadline, VM memory limit and total cache byte budget. Start one worker with the run’s limits, the feed self URL, whether the run is a trial, and a snapshot of settings. User-Agent and Browserless settings changes apply from the next run. The service retains the LLM and decision API keys and reads live LLM and decision settings per call. It removes both RSS credentials from the worker settings and keeps the RSS password in the parent redaction snapshot.
3. **Validate and render**. The worker converts the returned Lua table using the effective VM memory limit as a byte budget and validates it with `rss.Validate`. It then calls `rss.Render` with the self URL (section 10). The parent receives the item count in Done and reads the raw XML trailer into one buffer. Scheduled result transfer costs the parent about one copy of the XML. A trial also decodes the validated channel from gob. The calibration trial used about 300 MiB of additional parent memory for about 59 MiB of XML.
4. **Finish**. In one write transaction independent of the run deadline, read the current script status and effective interval. Update only the job for this script with `state = 'running' AND run_id = ?`. Set it idle, clear `run_id` and `started_at`, set `next_run_at` to finish time plus interval for an active script or null for a paused script, and update `last_success_at` only on success. If the job update matches zero rows, finish without any other writes.
5. **Commit the result** in the same transaction. On success, replace `outputs` if the content changed (section 10) and run `cache.MarkAndSweep`. On failure, keep the previous output and all cache entries. If the guarded job update matches no row (script deleted or run no longer owned), write nothing else and log the discarded result at info level. In both cases insert a `runs` row with `id = run_id`, with `item_count` present on success, then prune the script’s history beyond the newest 50 rows by `started_at DESC, id DESC`. If SQLite rejects the rendered RSS as too large, finish the run as a failure with `rendered RSS is too large to store`, keep the previous output and continue scheduling. Other database errors during finalization are fatal.

On shutdown, canceled runs that remain in progress are recovered at startup using Finish. Recovery finishes each running job as a failure with `error = "interrupted by restart"`, `logs = []`, the job’s original run ID and start time, and the restart time as the finish time.

Trial mode returns `{ok, error, logs, feed, xml, elapsed_ms}`. It leaves the draft unsaved and job state, output and stored cache untouched. Dispatched LLM calls are still logged (section 12).

## 10. Validation and RSS (internal/rss)

**Validation** of the result table:

- Channel keys exactly `title`, `link`, `description`, `items`; item keys exactly `guid`, `title`, `link`, `description`, `pubDate`. Unknown keys, missing keys or wrong types fail.
- Strings must be valid UTF-8. `guid` non-empty, unique, and free of XML-forbidden characters. `pubDate` an integer whose UTC year is within 1–9999 (pre-1970 dates are valid).
- `items` must be an array per 8.1 (`{}` is empty).
- Errors name the path: `items[3].pubDate: expected integer milliseconds`.

**Rendering**:

- RSS 2.0 with the `atom` namespace; `atom:link rel="self"` to the output URL; `rss.Render` omits `lastBuildDate`, so its output is deterministic and trial XML has no date. On publication the parent hashes that XML and compares it with the stored ETag in the finish transaction. If they match, the output row stays unchanged; otherwise it adds `lastBuildDate` with `rss.Stamp` and replaces XML, ETag and `built_at`. `lastBuildDate` and `built_at` are the run’s finish time. There is no `ttl`: a fixed interval would delay updates after manual runs, and unchanged polls only cost a 304.
- Text fields have XML-forbidden characters removed and are escaped by `encoding/xml`. `description` is sanitized with a bluemonday UGC policy first.
- `guid isPermaLink="false"`; `pubDate` RFC 1123Z.
- `etag` = hex SHA-256 of the XML before `lastBuildDate` is added, served as a weak ETag because content that returns to an earlier version gets a new date. XML without the self link fails the run and keeps the previous output.

**Route** `GET/HEAD /rss/{script_id}.xml` serves the latest output with `Content-Type: application/rss+xml; charset=utf-8` and a weak `ETag` and `Last-Modified` (from `built_at`) with 304 support. Access checks and cache headers are defined in section 13.1.

## 11. Scheduler (internal/scheduler)

- Every 5 minutes, the loop uses the injected `Clock` to scan `jobs` for `next_run_at <= now`, ordered by `next_run_at, script_id`. The due time is checked again when claiming.
- Take a free slot in the global gate (`concurrency`, default 2, shared with trials) without waiting; when none is free, end the poll and leave the remaining due scripts for the next poll. Each slot runs at most one worker. Changes to the gate size apply on restart. In one write transaction claim with `UPDATE jobs SET state = 'running', run_id = ?, started_at = ?, next_run_at = NULL` guarded by `script_id`, idle state, a non-null due time at or before now, and an existing active script. On zero rows, release the slot and skip. Otherwise read code, ordered selected feeds with their effective item limits, and effective execution limits in that transaction. Execute after it closes.
- Creation, pause, resume, interval edits and run now update due times as described in section 5.3; the scheduler is not woken, so a run-now request starts at the next poll with a free slot. In particular, pausing clears the due time even during a run, and resuming a running script leaves its current job in place. Finish schedules using the status and interval at finish time.
- On startup, send every running job through the same Finish path as an interrupted failure (section 9).
- Each poll calls the injected `LLMCalls.Prune(ctx)` to remove calls older than 30 days. Database errors are fatal.
- Graceful shutdown stops starting runs, cancels the parent context and waits at most 10 seconds.

## 12. Injected functions

Ordinary failures return `nil, err` (a string); wrong argument types raise a Lua error.

| Function | Rule |
| --- | --- |
| `ctx.feeds()` | Returns a fresh Lua table each call built from the cached Go result. Feed fields are `id`, `name`, `url`, `title`, `link`, `description`, and `items`. The configured feed `name` is always a string. `title` is the upstream channel `<title>`. The worker fetches and parses up to four feeds concurrently on the first call. The first failure cancels the rest and raises an error. Decoded feed text has a byte budget equal to the VM memory limit. Exceeding it fails the run with `feed data exceeds the memory limit` |
| `ctx.cache(key, fn)` | `key` non-empty string ≤ 1 KiB; section 8 |
| `ctx.hash(...)` | Arguments must be strings or nil |
| `ctx.time.now()` | `Clock.Now()` in UTC milliseconds |
| `ctx.sleep(seconds)` | The sandbox accepts integer or fractional Lua numbers from 0 to 60. It raises `ctx.sleep: seconds must be a number` for other types (including numeric strings) and `ctx.sleep: seconds must be between 0 and 60` for NaN or out-of-range values. If the wait would pass the run deadline, it raises `ctx.sleep: exceeds the run deadline` before calling `Host.Sleep`. Returns nothing on success |
| `ctx.log(...)` | `tostring` each argument, join with spaces |
| `ctx.json.decode(text)` | `luavalue.Decode` (shared with the cache and `ctx.llm.generate` JSON replies), then the metered `ToLua` path; CPU charged per 16 input bytes. Decodes one JSON value: objects become string-keyed tables, arrays become arrays, integers stay integers (out of int64 range they become floats), `null` becomes `nil`: an object field set to `null` is absent and `null` array elements are dropped, so later elements shift down. Returns `nil, "invalid JSON: ..."` for malformed input, trailing data or nesting deeper than 64, and `nil, "json too large"` for inputs over 5 MiB. Results count against VM memory |
| `ctx.time.parse(text, layout, opts?)` | `time.ParseInLocation` with the `tz` location (`time.LoadLocation`, `time/tzdata` embedded in `sandbox`, loaded locations cached per run); CPU charged per 16 bytes before the zone lookup; returns `UnixMilli`. Parses `text` with a Go reference-time `layout` (`time.ParseInLocation`) and returns UTC milliseconds. The only option is `tz`, a canonical IANA zone name (default UTC) used when the text has no offset; each `/`-separated segment starts with an uppercase letter and uses only letters, digits, `_`, `+` and `-`, at most 64 bytes in total, so `""`, `"Local"`, `localtime` and paths are rejected. A numeric offset in the text (`-07:00`, `-0700`, `-07`, `Z07:00`) overrides `tz`. A zone abbreviation (`MST`) is reliable only for `UTC`, `GMT` and abbreviations defined in `tz`; an abbreviation Go accepts but cannot resolve is read as offset 0 without an error (`CST` is UTC+0 without a matching `tz`). Text that does not match, values Go's parser rejects (such as February 30), or text over 256 bytes return `nil, "invalid time: ..."`; a layout over 256 bytes raises an error. Zone data is embedded as a fallback; host zone data, when present, takes precedence, so offsets follow the host's tzdata version |
| `ctx.json.encode(value)` | `luavalue.ToGo` with the VM memory limit as budget, then `luavalue.Encode` (the cache encoding). Encodes a string, boolean, finite number, `nil` (`null`) or a table that is a dense array or string-keyed map, without cycles and nested at most 64 deep. Object keys are sorted, an empty table encodes as `[]`, and floats keep a fractional part (`2.0`). Unsupported values raise an error naming the path, as do values whose encoding exceeds the VM memory limit |

**Fetching and parsing in the worker** (`ctx.http.fetch`, `ctx.http.unblock`, `ctx.html.extract`, `ctx.html.select`):

- `ctx.http.fetch`: options `method` (GET/POST/HEAD), `headers` (string map; the settings User-Agent unless overridden), `body`, `timeout` (1–3600 seconds, fractions allowed, default 30 seconds, always within the run deadline) for direct requests. Unknown options or wrong types raise. At most 5 redirects, each checked by netguard; each response body is capped at 5 MiB (exceeding returns `nil, err`); non-2xx is returned normally; `headers` are lowercase names with repeated values joined by `, `. Textual bodies (`text/*`, JSON, XML, JavaScript; sniffed when the type is missing) are converted to UTF-8 with `x/net/html/charset` (header, BOM, HTML meta); other bodies stay raw.
- `ctx.http.unblock(url, opts?)` takes an absolute HTTP(S) URL and returns rendered HTML as a string, or `nil, err` on ordinary failure. Options are `timeout` (1–3600 seconds, fractions allowed, default 30 seconds, bounded by the run deadline), `proxy` (`"residential"` or `"datacenter"`, with no proxy when omitted), `navigation`, `wait_selector`, and `best_attempt`. For example, `wait_selector = { selector = "#content", visible = true, timeout = 20 }` waits for a visible match. The table requires a nonempty CSS `selector` string. Both `visible` (boolean) and `timeout` (1–3600 seconds, fractions allowed) are optional. Browserless defaults apply to omitted wait fields. With `best_attempt = true` (default `false`), Browserless returns the page as-is if the wait fails or times out. Keep `wait_selector.timeout` well below the request timeout when using `best_attempt` so the response has time to arrive. Moonfeed does not enforce this recommendation. `timeout = 90, navigation = { wait_until = "domcontentloaded", timeout = 60 }` tunes page navigation: `wait_until` is `"load"`, `"domcontentloaded"`, `"networkidle0"` or `"networkidle2"`, and `timeout` (1–3600 seconds, fractions allowed) is the navigation timeout. Both fields are optional and Browserless defaults apply to omitted ones (its navigation timeout is typically 30 seconds, independent of the request `timeout`); the request `timeout` and the run deadline still bound the whole call, so keep `navigation.timeout` below them. `"domcontentloaded"` combined with `wait_selector` avoids waiting for ads and images. The worker maps the optional `navigation` table to `"gotoOptions":{"waitUntil":"domcontentloaded","timeout":60000}`, sending each field only when supplied and omitting `gotoOptions` when both are absent. Unknown options or wrong types raise. Without `browserless_endpoint`, it returns `nil, "browserless not configured"`. The worker resolves the target host and checks the netguard deny list (skipped with `ALLOW_PRIVATE_NETWORK`), then sends `POST {endpoint}/unblock` with `?proxy=<value>` when supplied. The JSON payload is `{"url": "<url>", "content": true, "cookies": false, "screenshot": false, "browserWSEndpoint": false}`. The worker maps the optional `wait_selector` table to `"waitForSelector":{"selector":"#content","visible":true,"timeout":20000}` for the example above. It sends the wait timeout in integer milliseconds only when supplied. It sends `visible` and the independent top-level `bestAttempt` only when true. The worker sends `Authorization: Bearer <token>` when a token is configured and forwards no script request headers. Non-2xx responses return `nil, "browserless returned HTTP <n>"`, invalid JSON responses return `nil, "browserless returned an invalid response"`, and missing or null `content` returns `nil, "browserless returned no content"`. The response body is capped at 5 MiB, and the HTML counts against VM memory. The target page's status and final URL are unavailable. Redirects and subresources loaded inside Browserless are outside Moonfeed's egress control.
- `ctx.html.extract(html, base_url)`: readeck/go-readability; `content` sanitized with the bluemonday UGC policy, `text` trimmed, `title`/`byline` nil when empty; `nil, "no readable content found"` without an article.
- `ctx.html.select(html, css, prop?, opts?)`: Cascadia compiles the CSS selector list and matches elements from a `golang.org/x/net/html` parse tree. The sandbox traverses the tree in document order with periodic cancellation checks and emits one string per matching element. No matches yield an empty array. A metered writer charges serialization and text output incrementally to the Lua VM quota, which also covers the results table and attribute values. Nested matches can produce output larger than the input. Quota exhaustion raises `memory limit exceeded`.
- Omitted or nil `prop` serializes outer HTML, so source bytes can change. The exact string `textContent` collects descendant text including script and style text, with whitespace preserved and HTML entities decoded according to parser rules. It skips comments and HTML template contents. Other strings select attributes, returning an empty string for missing attributes. HTML names match case-insensitively, foreign SVG and MathML names match exactly, and qualified names such as `xlink:href` match namespaced attributes.
- The default full-document parser drops standalone table tags outside tables. `opts = { fragment = true }` uses a template parsing context and drops `html`, `head`, and `body` wrappers. It preserves standalone table tags such as `tr` and `td` when the first element of the fragment is a table element (whitespace, comments or text may precede it), as when re-querying a serialized row or cell. Per the HTML template insertion mode, the first start tag selects the mode once: in `<div></div><tr><td>A</td></tr>` the leading `div` selects "in body", which drops the later `tr` and `td` tags.
- Cascadia v1.3.5 supports universal, type, class, ID and attribute selectors, descendant, child and sibling combinators, and selector lists. Matching pseudo-classes include the `:nth-*()`, `:first-*`, `:last-*` and `:only-*` child and type selectors, `:empty`, `:root`, `:not()`, `:has()`, `:lang()`, `:link`, `:enabled`, `:disabled`, and `:checked`. Extensions include `:input`, `:contains()`, `:containsown()`, `:matches()`, `:matchesown()`, `:haschild()`, `!=`, and `#=`. The selectors `:visited`, `:hover`, `:active`, `:focus`, and `:target` parse and never match. `ParseGroup` rejects `:is()`, `:where()`, `:any-link`, `:scope`, `:dir()`, `:placeholder-shown`, and pseudo-elements such as `::before`. An invalid member rejects the entire selector list. The traversal can match elements inside HTML templates.
- Both `ctx.html.extract` and `ctx.html.select` return `nil, "html too large"` for inputs over 5 MiB. A selector compilation failure returns `nil, "invalid selector: ..."`. Wrong argument types and unknown options raise an error.
- No per-run call limit; the run deadline bounds them.

**LLM** (`ctx.llm.generate` in the worker, requests and usage in the parent):

- Options are `system` and `json`. Unknown options and wrong types raise a Lua error.
- If the prompt and system message total more than 16 MiB, the worker returns `nil, "llm request too large"` before dispatch.
- Return `nil, "llm not configured"` without a base URL, key or model configured in settings.
- `POST {base}/chat/completions` with a plain client and `Authorization: Bearer <key>`. The body includes the configured `model` and `messages = [system?, user]`, and omits `max_tokens`. Use `llm_timeout_sec` within the run deadline and cap replies at 8 MiB. Non-2xx returns `nil, "llm returned HTTP <code>[: <error.message>]"`.
- `json = true` adds `response_format: {"type":"json_object"}`. The sandbox strips a code fence and decodes with the `luavalue` JSON codec (`nil, "invalid JSON reply: ..."` on failure).
- Before `Chat`, the host checks `Usage.Exceeded`. If the limit is positive and `Today` is at least the limit, return `nil, "daily token limit exceeded"`. `Today` sums input and output tokens from `llm_calls` with `called_at` at or after UTC midnight and before the next UTC midnight, treating null counts as zero. `GET /api/stats` uses the same aggregate. In-flight calls can take the total over the limit.
- `Chat` returns the reply, usage and any error. A dispatched request returns the configured model sent, with prompt and completion counts when reported. An undispatched request returns an empty model. If the model is nonempty, the host calls `Usage.Record` on a context detached from run cancellation, for scheduled and trial calls alike.
- `Record` inserts one row with the clock’s UTC timestamp. Look up the script ID in `scripts` so an empty or deleted script maps to null. Derive status from whether the call returned an error. Store the redacted error or an empty string, and use null token counts when the API reported no usage. A record database error is fatal. `Prune` deletes rows with `called_at < now - 30 days` on each scheduler poll.

**Decision** (`ctx.llm.decide` arguments in the worker, request and usage in the parent):

- The worker converts `state` (string or table) and `questions` with the `luavalue` codec within min(VM memory, 16 MiB); a conversion over budget returns `nil, "decision request too large"`, other conversion errors and wrong argument types raise a Lua error. `questions` must be a non-empty object of non-empty question objects; question types, criteria and counts are not checked. The only option is `model` (non-empty string).
- The parent takes one settings snapshot per call. The effective model is `opts.model` or `decision_model`; without `decision_url`, `decision_api_key` or an effective model it returns `nil, "decision not configured"` without dispatch. The body is exactly `{model, state, questions}`; over 16 MiB returns `nil, "decision request too large"` without dispatch.
- `POST decision_url` as a full endpoint with a plain client, `Authorization: Bearer <key>`, `llm_timeout_sec` and an 8 MiB reply cap. A 2xx reply must be an object whose `answers` is an object; its raw bytes are decoded in the worker into the returned table. Non-2xx returns `nil, "decision returned HTTP <code>[: <text>]"`, where text comes from `detail` (string; validation array rendered as `loc: msg` for up to 3 entries; or object `message`) or `error.message`, truncated to 1000 bytes. Errors are redacted.
- Quota and logging follow the LLM rules above: `Usage.Exceeded` before dispatch, `Usage.Record` for dispatched calls with the model sent and `usage.input_tokens` / `usage.output_tokens` (null when absent).

**netguard**: `net.Dialer.Control` checks the dialed IP (covering redirects and DNS rebinding); rejects loopback, RFC 1918, `fc00::/7`, link-local, `100.64.0.0/10`, `0.0.0.0/8`, unspecified, multicast, broadcast, documentation ranges and IPv4-mapped forms; `Transport.Proxy = nil`; `ALLOW_PRIVATE_NETWORK=true` disables the deny list. Used by upstream feed fetches, feed checks and `ctx.http.fetch`; the LLM, decision and Browserless endpoints use a plain client.

## 13. HTTP API (internal/httpapi)

One listener serves these areas. All `GET` routes also answer `HEAD`.

| Path | Authorization | Behavior |
| --- | --- | --- |
| `GET/HEAD /rss/{id}.xml` | Public or HTTP Basic | Stored RSS output. Other unmatched paths under `/rss/` return 404 |
| `/api/…` | Session and CSRF, with login using password and CSRF | Internal SPA API. Unknown paths and wrong methods return JSON 404 after applicable checks |
| `/external/…` | Bearer token | Authentication precedes routing. Unknown paths and wrong methods return JSON 404 with a valid token and 401 without one |
| `GET/HEAD /healthz` | Public | Health check |
| Remaining `GET/HEAD` paths | Public | SPA assets and `index.html` fallback. Keep `/rss/`, `/api/` and `/external/` reserved |

### 13.1 Authentication and security

- `POST /api/login {password}`: sha256 both sides, `subtle.ConstantTimeCompare`; signed cookie (`HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` over https, 30 days). Login failures are rate limited (10 per minute).
- Internal API mutations require one `Content-Type: application/json` header. If `Origin` is present, it must be a single header equal to `APP_URL`.
- A signed session is required for `/api/*` except `/api/login`. The SPA and health check are public.
- For `GET/HEAD /rss/{id}.xml`, one query left joins `scripts` to `outputs` to read `auth_required`, XML, ETag and `built_at` in the same snapshot. A missing script returns 404. A protected script requires HTTP Basic, checked against one current settings snapshot. If either configured field is empty, all requests for the protected output are denied. Hash the supplied and configured username and password with SHA-256. Evaluate `subtle.ConstantTimeCompare` for both fields and combine the results with `&`.
- Denied requests return 401 with `WWW-Authenticate: Basic realm="Moonfeed", charset="UTF-8"` and `Cache-Control: no-store`, with no ETag or XML. Authorization precedes the unpublished-output 404 and conditional requests. The 401 response can reveal that a protected script exists. Basic has no rate limit or delay and requires any configured password to be at least 16 Unicode code points.
- Public output uses `Cache-Control: max-age=300`. Protected output uses `Cache-Control: private, no-cache`, including on 304. Previously public XML may remain in caches or feed readers.
- API tokens grant all external operations. A name is required, 1–64 Unicode code points after trimming, with ASCII control characters forbidden. Duplicate names are allowed. The limit is 20 tokens including expired tokens.
- A token is `mft_` followed by 32 random bytes encoded as unpadded base64url. The random reader is injected. Store the hex SHA-256 of the full token and the last four characters as `hint`. Return plaintext only on creation.
- The injected clock validates that a supplied expiry is in the future and rejects authentication at or after that instant. Expired tokens remain listed until deleted. Tokens have no update route. Deletion revokes access on the next request because authentication looks up the hash on every request. Successful authentication sets `last_used_at` when missing or at least 60 seconds old. Unexpected database errors return 500.
- `/external/` accepts only `Authorization: Bearer <token>` with a case-insensitive scheme. Cookies, Basic and query parameters do not authorize it. Bearer credentials grant no access to `/api/` or protected `/rss/` outputs. A missing, malformed, unknown, expired or deleted token returns the same 401 `unauthorized` error and `WWW-Authenticate: Bearer realm="Moonfeed"`.
- External mutations require one `Content-Type: application/json` header or return 403 `forbidden`. There is no CSRF or `Origin` check, CORS support or in-process bearer failure rate limit. The authorization header and token are kept out of logs and errors.
- Headers: `X-Content-Type-Options: nosniff` and `Referrer-Policy: same-origin`. `/api/` and `/external/` carry `Cache-Control: no-store`. Outside feed GET/HEAD and health requests, CSP is `default-src 'self'; frame-src 'none'; img-src * data:; style-src 'self' 'unsafe-inline'`.

### 13.2 Routes

Internal API

| Method and path | Purpose |
| --- | --- |
| `POST /api/login`, `POST /api/logout`, `GET /api/session` | Session |
| `GET /api/feeds`, `POST /api/feeds` | List feeds. Create checks the URL with one fetch and defaults the name to the upstream title |
| `GET/PATCH/DELETE /api/feeds/{id}` | Read, edit or delete a feed. A changed URL is checked with one fetch. `max_items: null` follows the global default; omitting it preserves the current value |
| `GET /api/stats` | Script and feed counts, running job count and daily LLM usage |
| `GET /api/scripts`, `POST /api/scripts` | List script summaries or create a script |
| `GET /api/scripts/{id}/runs`, `GET /api/scripts/{id}/runs/{run_id}` | Run history newest first (no logs; 404 for an unknown script); one run with `logs` |
| `GET /api/scripts/{id}/cache?prefix=&after=&limit=` | `{total_count, total_bytes, entries: [{id, key, size_bytes, created_at}], next_after}` ordered by key (section 8.2); 404 for an unknown script |
| `GET /api/scripts/{id}/cache/{entry_id}` | One entry with `value` (display text) and `truncated`; 404 when the entry does not belong to the script |
| `POST /api/scripts/{id}/cache/delete` | Delete `{entry_ids}` (at least one) of the script; returns `{deleted}`. Unknown IDs are ignored |
| `GET/PATCH/DELETE /api/scripts/{id}` | Read, edit or delete a script. Code changes are compiled first; syntax errors include the line. Pause or resume with `PATCH` and `{"status":"paused"}` or `{"status":"active"}` |
| `POST /api/scripts/{id}/run` | Run now: make an active idle script due no later than now (no body). 204 on success, 404 for an unknown script, 409 `conflict` when the script is paused or running |
| `POST /api/trial` | Run `{script_id?, code, feed_ids, timeout_sec?, memory_mib?}`. `script_id` selects a cache to read. Null or omitted limits use global defaults; overrides use the same timeout and memory ranges as scripts |
| `GET/PUT /api/settings` | Settings (LLM key, Browserless token and RSS password masked) |
| `GET /api/script-docs` | Embedded Markdown for LLMs: script shape, `ctx` functions, input and return value, sandbox rules, an example |
| `GET /api/tokens` | List `{id, name, hint, created_at, expires_at, last_used_at, expired}` newest first. `expired` uses the injected clock |
| `POST /api/tokens` | Create from `{name, expires_at?}`. `expires_at` is UTC Unix milliseconds. Omitted or null means no expiry. Returns 201 with the listed fields plus plaintext `token` |
| `DELETE /api/tokens/{id}` | Delete and revoke. Returns 204, or 404 for an unknown token |
| `GET /api/api-docs` | Embedded agent skill from `internal/apidocs/apidocs.md` as `text/markdown; charset=utf-8` |

External API (`/external/api/v1`)

| Method and relative path | Purpose |
| --- | --- |
| `GET /scripts` | List script summaries, same as `GET /api/scripts` |
| `GET /scripts/{id}` | Script detail including `code` and `last_logs`, or 404 |
| `POST /scripts` | Create with the same body, validation and syntax check as the internal API. Returns 201 with script detail |
| `PATCH /scripts/{id}` | Same partial update as the internal API, including pause and resume. Returns script detail or 404 |
| `POST /trial` | Same draft trial body and result as the internal API. Shares the execution gate and LLM quota. Never writes the cache, output or run history |
| `GET /feeds` | Configured feeds, same as `GET /api/feeds` |
| `GET /script-docs` | Same embedded script documentation as `GET /api/script-docs` |

Both APIs share handlers and wire types for these routes. External v1 changes may add optional request fields or additional response fields. Preserve existing field names and meanings, status codes and error codes. Introduce a new version for breaking changes and split shared handlers when internal changes require it. Clients branch on HTTP status and `error.code`. Update `internal/apidocs/apidocs.md` with external route or wire changes.

Feed objects contain `id`, `name`, `url`, `max_items`, `created_at` and `used_by` (an array of `{id, name}` script references). `max_items` is nullable, with overrides from 1 to 500.

A script summary contains `id`, `name`, `status` (`active` or `paused`), boolean `auth_required`, nullable `interval_min`, `timeout_sec`, `memory_mib` and `cache_mib`, and `feed_ids`. Its `output_url` is built as `APP_URL/rss/{id}.xml`. It includes job `state` (`idle` or `running`) and nullable `started_at`, `next_run_at` and `last_success_at`. `started_at` is the current run’s start time and is null while idle. `last_run` is null before the first finish or contains `{id, started_at, finished_at, status, error, item_count?}` from the newest run. Script detail adds `code` and `last_logs` (empty before a run finishes).

Create accepts `name`, `code`, `feed_ids`, optional `status` (default `active`), optional boolean `auth_required` (default `false`) and the four optional interval and limit overrides. Patch accepts the same fields as optional. Omitted `auth_required` preserves the stored value on patch. For an override, explicit null follows the corresponding global default and omission leaves the stored override in place. Overrides use the corresponding default’s validation range below.

Stats returns `{scripts: {total, active, paused, succeeded, failed}, feeds, running, llm: {tokens_today, daily_limit}}`. The success and failure counts use each script’s newest run. Scripts that have never finished count in neither. `running` counts jobs in the running state.

Errors use `{ "error": { "code": "validation", "message": "...", "field": "url" } }`, with `field` optional. A script syntax error on create or patch returns 422 with `error.code: validation` and `error.field: code`. The message includes the line. Codes: `validation` (422; 400 from the trial handler), `not_found` (404), `unauthorized` (401), `forbidden` (403), `conflict` (409, the resource's current state forbids the action), `rate_limited` (429), `internal` (500).

**Timeouts and limits**: request bodies are capped at 1 MiB (script code at 256 KiB); headers at 64 KiB. Handlers use the request context, so a client disconnect cancels the work.

- The trial route has no server write timeout; the run deadline bounds it, and closing the page cancels it.
- Feed create and URL checks use the fixed 30-second fetch timeout.
- Other routes: 30 seconds.

### 13.3 Settings

Masks show only the last 4 characters (`••••abcd`; secrets of 8 characters or fewer show only `••••`). In `PUT`, an omitted or `null` secret means unchanged and an empty string means cleared. The settings service keeps an atomic snapshot.

| Group | Key | Default | Validation |
| --- | --- | --- | --- |
| Scheduling defaults | `concurrency` | 2 | 1–8 |
| | `default_interval_min` | 60 | 15–525,600 minutes |
| | `default_max_items` | 20 | 1–500 |
| | `default_timeout_sec` | 600 | 30–3600 seconds |
| | `default_memory_mib` | 128 | 16–1024 MiB |
| | `default_cache_mib` | 100 | 1–1024 MiB |
| Fetching | `user_agent` | `Moonfeed/<version>` | Nonblank, with no ASCII control characters except tab |
| Browserless | `browserless_endpoint` | empty | Empty or HTTP(S) URL with a host and no query or fragment |
| | `browserless_token` | empty | No ASCII control characters except tab |
| LLM | `llm_base_url` | empty | Empty or HTTP(S) URL with a host and no query or fragment |
| | `llm_api_key` | empty | No ASCII control characters except tab; required on save when `llm_base_url` is set |
| | `llm_model` | empty | Nonblank on save when `llm_base_url` is set (these two save-only rules are not applied when loading at startup; incomplete settings act as "llm not configured") |
| | `llm_timeout_sec` | 120 | 5–600 seconds |
| | `llm_daily_token_limit` | 0 (unlimited) | ≥ 0 |
| Decision | `decision_url` | empty | Empty or an absolute HTTP(S) endpoint URL without query or fragment |
| | `decision_api_key` (secret) | empty | No ASCII control characters other than tab; required on save when `decision_url` is set |
| | `decision_model` | empty | Nonblank on save when `decision_url` is set (save-only like the LLM rules; incomplete settings act as "decision not configured") |
| Output authentication | `rss_auth_username` | empty | Empty or a username with no colon or ASCII control characters |
| | `rss_auth_password` (secret) | empty | Empty or at least 16 Unicode code points, with no ASCII control characters |

**Fixed constants** (`internal/settings/limits.go`). Minimum interval 15 minutes, default fetch timeout 30 seconds, 5 MiB per response body for feed fetches, `ctx.http.fetch` and `ctx.http.unblock`, and LLM call retention 30 days. HTML inputs to `ctx.html.extract` and `ctx.html.select` and JSON inputs to `ctx.json.decode` are capped at 5 MiB, and LLM replies are capped at 8 MiB (section 12).

## 14. Frontend (web/)

### 14.1 Project

- Vite + `@solidjs/vite-plugin` + TypeScript + `solid-js`/`@solidjs/web` 2 + `@solidjs/router` 2; Tailwind CSS 4 + daisyUI 5 with minimal custom CSS.
- zh/en message catalogs as typed objects with identical keys; browser language by default, switchable and remembered in localStorage. Server errors stay English; the UI translates by `error.code`.
- Vite on 5173 proxies `/api`, `/rss` and `/external` to `127.0.0.1:8080`. Builds to `web/dist`, embedded by `web/embed.go`. The `dev` build tag (used by `devenv up`) swaps in `web/embed_dev.go`, which embeds nothing, so the backend serves no SPA (404) and `web/dist` need not exist.

### 14.2 Pages

| Route | Content |
| --- | --- |
| `/login` | Password login |
| `/` | The summary shows script counts (total, paused, last run succeeded, last run failed), feed count, runs in progress and today's LLM token usage against the daily limit. The script list has separate All, Failed and Paused filters, each with a count. Each entry shows the name, run and pause status, output protection, last run and last success times and last error. Active idle scripts whose due time has passed appear as queued. Creating or duplicating a script immediately stores a paused script (new: a localized "Untitled script" name, empty code, no feeds; duplicate: the source's code, feeds, overrides and protection with a localized "{name} copy" name) and opens it. Users can copy the output URL. Run now is disabled while a script is paused, running or queued. The list refreshes silently while a script is queued or running and at the earliest future due time, pausing while the page is hidden |
| `/scripts/:id` | Script page (below) |
| `/feeds` | Feed list with `used_by`; add and edit in a modal (URL, name, N with a "use the global setting" toggle showing the current default); delete with a confirmation listing affected scripts and noting outputs change only after their next successful run; OPML import parsed in the browser (outlines with `xmlUrl`, existing and repeated URLs skipped) with a preview to select entries, then one `POST /api/feeds` per entry (at most 4 concurrent, each checked by its own fetch), partial success with per-entry results, list refreshed when the dialog closes; no import endpoint |
| `/settings` | The settings in section 13.3 are grouped on one page under Scheduling and defaults, Fetching, LLM, Decision and Output authentication. Fetching includes Browserless settings. |
| `/tokens` | List token metadata, create a token, confirm deletion and open API documentation |

The shell has a top bar with the four sections and a preferences popover (language, light/dark/system theme and logout); success feedback uses toasts.

**Script page**. The header shows the name, run status, a lock badge for protected output and the output URL. The name is edited inline in the header. A Scheduled runs switch in the header sets `status`, submitted with Save like every other field. The run badge shows running while `state` is `running`. When idle, it shows the latest run result or indicates that the script has never run. Paused scripts have a separate badge here and on the home list.

The editor stays visible beside an inspector with Preview, Settings, Run history and Cache tabs (below the editor on narrow screens). Feed selection is a picker above the editor. The Settings tab has the limit overrides, an output protection toggle and delete controls. With protection on and either RSS credential unset, a warning links to Settings and says nobody can read the feed until both are set. Interval, timeout, memory and cache overrides each have a follow-global-default toggle. CodeMirror highlights Lua and error lines, autosaves the code draft to localStorage. An Unsaved changes badge is set by any edit to the script's code or fields (not by search inputs) or by opening with a restored code draft, and cleared by a successful save; leaving the page with unsaved changes asks for confirmation. Ctrl/⌘+S saves the script, and the page stays open after saving. **Script documentation** fetches `GET /api/script-docs` when opening the modal, which includes a **Copy** button. The Preview tab shows the trial result, then the latest scheduled run's error and logs. The **Cache** tab shows usage against the effective cache limit, a key-prefix search, key-ordered rows with load more, an expandable read-only value with copy, and multi-select deletion with confirmation (select all covers loaded rows; no clear-all action).

**Trial run** executes the draft with the current feed selection, timeout and memory, including while paused. The result shows channel metadata and items with titles, links, publication dates and inline descriptions. Users can expand or collapse items individually or all at once. Logs and errors appear as text. An error line from the submitted code is mapped through edits made since and marked where that line now is, or not marked when it was deleted. The response still carries `xml`, but the panel does not display it. Only HTTP(S) item URLs become clickable. `/api/trial` sanitizes channel and item descriptions with the output’s bluemonday UGC policy with relative URLs disabled, adding `target="_blank"` and `rel="noreferrer"` to links.

**Tokens page**. List names, masked hints, creation, expiry and last-use times, with an expired indicator. Create with 1 hour, 1 day (default) or no expiry, with a warning for no expiry. The result shows the plaintext once with copy, the API base URL from `location.origin` and a curl example using `$MOONFEED_TOKEN`. Deletion requires confirmation that clients immediately lose access. **API documentation** loads `GET /api/api-docs` on open. Both documentation actions use the shared `docs-dialog.tsx` to render and copy the raw Markdown.

### 14.3 Requests

A thin `api.ts`: one error format, redirect to login on 401. Page data uses Solid 2's async primitives; no state management library. Feed requests, page, editor and messages live in `api/feeds.ts`, `pages/feeds.tsx`, `pages/feed-editor.tsx` and `i18n/messages/feeds.ts` under `web/src/`.

## 15. Testing

Put each behavior in the cheapest layer that proves it. Rules, edge cases, races and error mapping stay in fast tests. Native tests cover OS process and disk behavior. End-to-end tests cover user journeys across the SPA, HTTP API, runner and SQLite.

### 15.1 Fast tests (`devenv shell -- tests`)

Run during development and by CI on every push. Go runs `go test -race -timeout=30s ./...`; the frontend runs Vitest.

- **Go isolation**: no disk, network, sockets, external services or real time. Inject `Clock`, `NewID`, the HTTP transport (fake `http.RoundTripper` serving upstream feeds and LLM replies) and in-memory SQLite; wait on fake ticks or channel signals.
- **In-memory SQLite**: each test opens a uniquely named shared in-memory database (memdb VFS) used by both the read and write pools, and keeps one connection open for the test's lifetime. Restart recovery is tested by building a new service on the same live database.
- **Time**: runner and scheduler tests use the fake `Clock` for run deadlines and scheduler waits.
- **Worker**: `workertest.PipeSpawner` runs the worker in-process over `io.Pipe` with injected dependencies. Native worker tests cover killing and reaping a CPU-only loop.
- **Concurrency**: where a test needs an ordering (for example a script deleted during a run), it uses channel barriers in fakes, not sleeps.
- **Frontend isolation**: behaviour tests in `web/test/` render the whole app with happy-dom and Testing Library, with the `src/api/` modules mocked in `web/test/setup.ts`; no real browser.

| Area | Content | Method |
| --- | --- | --- |
| Unit | fingerprint framing vectors, upstream mapping and first-N dedupe, value codec round trips and rejections, return value validation, sanitizing, XML character handling, netguard IP table, RSS golden files | table-driven |
| Store | cascades, per-script cache byte quota, mark and sweep, run ownership on Finish, deletion during a run, restart recovery, migration 003 with existing data | in-memory SQLite |
| Sandbox | allowlist and Lua 5.5 behaviour (`luaprobe`), limit classification, error line numbers, entry chunk return | golua |
| Scenarios | every core.feature scenario, including scheduling, run now, pause and resume, publication, path separation, external API access, output access and per-script cache limits | `internal/scenario`: Fake Clock, fake `NewID`, fake upstream transport, gofeed parses the output as a reader would |
| Host functions | fetch, Browserless, encoding (`webfetch`); article extraction and CSS selection (`sandbox`); `ctx.sleep` validation, deadline check and cancellation (`sandbox`, worker); LLM, per-call recording, daily quota and pruning (`llm`, runner host) | fake `http.RoundTripper`; IP-literal targets, no DNS; fake host for `ctx.sleep` sandbox tests and fake `Clock` for worker waits |
| API tokens | generation and hashing, name and expiry validation, expiry boundary, limit including expired tokens, last-use throttling and revocation | injected random reader, fake clock and in-memory SQLite |
| HTTP API | path separation, RSS access, challenges and cache headers for GET and HEAD, conditional requests, publication after enabling protection, settings secret masking, token management and API docs | in-memory SQLite and handler requests |
| External API | authentication matrix across routes (missing, wrong scheme, malformed, unknown, expired, deleted and session-only), reserved paths and wrong methods, JSON mutation check, no-store, cross-area credential rejection, v1 wire contracts, trial cancellation and route coverage in `apidocs.md` | in-memory SQLite and handler requests |
| Frontend | lint, `tsc`, login, script list, run now, queued badge and silent list refresh, create and duplicate, scheduled runs switch, unsaved-changes leave prompt, script limit fields and trial UI, feeds, settings, output protection toggle, warning and badge, preferences, token lifecycle and both documentation modals | Vitest + happy-dom |

### 15.2 End-to-end tests (`devenv --profile e2e shell -- e2e`)

- Opt-in devenv profile: the default shell never downloads a browser and has no `e2e` command. The profile sets `PLAYWRIGHT_BROWSERS_PATH` to nixpkgs' `playwright-driver` browsers (headless Chromium only), `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1` and `PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS=true`. `@playwright/test` in `web/package.json` must equal `pkgs.playwright-driver.version`; bump it after `devenv update`.
- The `e2e` script creates a temporary directory, builds `web/dist` and the binary into it (or uses a prebuilt `E2E_MOONFEED_BIN`), and runs `pnpm --dir web exec playwright test` with `E2E_MOONFEED_BIN` and `E2E_DATA_DIR`. Extra arguments go to Playwright.
- Playwright starts the binary (temporary disk database, `ALLOW_PRIVATE_NETWORK=true`) and `web/e2e/fixtures/server.ts`, a local site serving RSS and Atom feeds; tests never reach the internet. Ports, password and the stored session live in `web/e2e/env.ts`; a `setup` project signs in through the API.
- Tests share one server and database and run serially, so each spec creates its own feeds and scripts and asserts only on them. Playwright sets `locale: 'zh-CN'`; select elements by role and accessible name with the `zh-CN` copy, and name each test after the core.feature scenario it covers.
- Journeys: sign in; add a feed (success and an unreachable URL); import an OPML file with reachable, unreachable and existing feeds; create a script selecting two feeds, trial-run it and see the items and logs, then an invalid return value with its field path; save with a syntax error and see its line; with unsaved changes, browser Back asks to leave (Stay keeps the address and edits, Leave navigates) and reloading restores the code draft; delete a feed used by a script and see the confirmation; the output URL of a script whose code always fails returns 404; trial runs that fetch and extract a Shift_JIS page, use a CSS selector to collect link attributes, and recover after deadline and memory failures; configuring the LLM in settings, trial-running `ctx.llm.generate` and seeing today's tokens on the home page. The output protection journey configures credentials in the signed-in UI, enables protection on a paused (never published) script, checks anonymous and wrong-password 401 in a cookie-free context, Basic reaching the unpublished 404, an admin session cookie denied with 401, and that rotating the password rejects the old credentials. Serving published protected XML is covered by the scenario and httpapi tests. Scheduling rules stay in the scenario tests.
- `run-now.spec.ts` checks that a paused script's disabled run-now button does not let a click through to the row link (browser hit testing), and that a new script switched to scheduled runs and saved shows as queued with run now disabled. The scheduler claims due scripts only at startup and every 5 minutes, so run-now scheduling stays in the scenario tests.
- `paths.spec.ts` exercises the SPA, health, RSS and internal API on one origin and checks 404s under `/rss/` and `/api/`.
- `tokens.spec.ts` opens the API skill, creates a token in the UI and uses it without cookies to read script docs and feeds, trial-run a draft, and create, read, patch and list scripts. A second journey deletes a token in the UI and verifies the next request returns 401. Expiry timing stays in fast tests.
- CI (`.github/workflows/e2e.yml`): an `e2e` workflow on non-draft pull requests, on `main` and on demand; failures upload the Playwright report and traces.

### 15.3 Native tests

- `go test -tags workerprocess ./internal/worker/` covers spawning a real worker, killing and reaping a stuck worker, watchdog exit 86, worker crashes and the golua memory quota. CI runs it on Linux, macOS and Windows. The devenv `e2e` command also runs it.
- `go test -tags native ./internal/store/` exercises the store on disk.
- The Unix calibration harness measures worker and parent memory. Run `go test -tags calibrate -run Calibrate ./internal/worker/`.

## 16. Risks

| Risk | Mitigation |
| --- | --- |
| golua is alpha | `luaprobe` regression tests, per-run worker processes, strict allowlist, compilation outside VM limits and panic recovery |
| Large host allocations escape VM memory accounting | `RequireBytes` for fetched bodies, built tables and CSS selection output, VM memory budget for return conversion, a cap on transmitted XML and a worker Go memory watchdog. A single allocation can exceed the kill threshold between samples |
| Several scripts fetching the same feed | single user, low volume; coalescing is not implemented |
| Concurrent workers increase deployment memory | size the container for the service plus concurrency times peak worker memory, with room for the XML buffers and decoded trial channels. `GOMEMLIMIT` sets the service’s Go soft limit |
| Long trial runs hold an HTTP request open | disconnect or deadline cancels the run. The result waits for any in-flight parent cache or LLM call to finish |
| Browserless loads redirects and subresources outside netguard | only the submitted target URL is checked; documented in the settings page |
| A run that keeps failing keeps an old output online | the script list shows the failure prominently |
| Some OpenAI-compatible services reject `response_format` | clear error; the script degrades |
| Admin UI reachable on all interfaces | Password, login rate limit and deliberate port exposure through a port mapping, firewall or reverse proxy |
| API token leaks in an agent transcript or shell history | Skill uses an environment variable. The UI defaults to one day, shows last use and supports immediate revocation |
| Shared handler changes break v1 clients | Compatibility rules and wire contract tests |
