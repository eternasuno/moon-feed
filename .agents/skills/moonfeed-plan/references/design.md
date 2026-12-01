# Moonfeed Detailed Design (v0.4)

Dec 1, 2026 · Refines [core.feature](core.feature) (core business rules) and [feed-moon.md](feed-moon.md) (specification)

This document only says how things are built. Business rules come from core.feature first, then the specification; on conflict, fix the rules first, then this document.

## 1. Scope and constraints

- The core phase (milestones 0–1) implements core.feature. Later phases are marked where they appear.
- Single instance, single process. Concurrency relies on in-process synchronization and SQLite's single writer. On startup the process takes a `flock` on `DATA_DIR/moonfeed.lock` so a second instance cannot start by mistake.
- Output: one statically linked Go binary (`CGO_ENABLED=0`) plus the SQLite files in `DATA_DIR`.
- Code follows `.golangci.yml` (functions at most 40 lines, cognitive complexity at most 10) and `web/biome.json` (functions at most 40 lines, files at most 300 lines): split packages by responsibility and keep functions short.
- All languages and dependencies use the latest stable versions. `go.mod` has no `toolchain` line; run `go get -u ./...` and `pnpm up --latest` before each milestone.
- Business validation lives in code; the database only enforces integrity (primary keys, NOT NULL, foreign keys, uniqueness).

## 2. Version baseline (checked 2026-12-01)

| Item | Version | Notes |
| --- | --- | --- |
| Go | 1.27 | devenv uses `pkgs.go_1_27` (devenv-nixpkgs rolling has 1.27.3); `go.mod` says `go 1.27` |
| golangci-lint | v2 latest (2.15.0) | Go tool declared in `go.mod`, run with `go tool golangci-lint`; CI needs only Go |
| github.com/arnodel/golua | v0.4.1 | Lua 5.5; the prototype passes on Go 1.27.4 (with `-race`), API compatible with v0.1.2 |
| modernc.org/sqlite | v1.64.0 | Pure Go |
| github.com/google/uuid | latest | UUID v7 via `NewV7` |
| github.com/mmcdole/gofeed | v1.5.0 | |
| codeberg.org/readeck/go-readability/v2 | v2.1.3 | Fetch phase; the go-shiori version is archived |
| github.com/PuerkitoBio/goquery | v1.14.0 | Fetch phase |
| github.com/microcosm-cc/bluemonday | v1.0.27 | Already the latest |
| golang.org/x/net | v0.63.0 | `html/charset`, fetch phase |
| solid-js, @solidjs/web | 2.0.4 | |
| @solidjs/router | 2.0.1 | |
| @solidjs/vite-plugin | 3.0.1 | The old `vite-plugin-solid` only supports Solid 1 |
| vite | 8.4.0 | |
| typescript | 7.0.2 | |
| codemirror, @codemirror/legacy-modes | 6.0.2, 6.5.5 | Lua highlighting |

| tailwindcss, daisyui | 4.x, 5.x latest | Styling through `@tailwindcss/vite`; prefer daisyUI component classes over custom CSS |

## 3. Package layout

```
cmd/moonfeed/          main: config, lock, open DB, wiring, start, graceful shutdown
internal/config/       environment parsing and validation
internal/clock/        Clock interface (Real / Fake): Now, After
internal/ids/          NewID function (uuid.NewV7 by default), replaceable in tests
internal/store/        open SQLite, permissions, migrations, transaction helpers
internal/netguard/     egress policy: private-range-rejecting Dialer, redirect checks, http.Client factory
internal/source/       read a feed's source by kind into an ordered item list (core: rss_url)
internal/feed/         dedup keys, tracked-item computation and the dispatch transaction
internal/scheduler/    fetch scheduling loop
internal/item/         item model, return value validation, HTML sanitizing
internal/sandbox/      golua runtime: allowlisted environment, limits, Lua value conversion, result classification
internal/hostapi/      injected functions: core log, feed; fetch phase fetch, extract, html.select; LLM phase llm
internal/worker/       claiming, running, committing results, startup recovery
internal/trial/        trial runs: ad hoc source read, run the draft
internal/settings/     settings model, defaults, atomic snapshot, redaction
internal/rss/          RSS rendering
internal/httpapi/      REST API, login, static assets, feed routes
internal/e2e/          end-to-end tests for core.feature scenarios (_test.go only)
internal/luaprobe/     golua regression tests (kept and extended)
web/                   SolidJS app; web/embed.go
```

Dependencies are strictly one-way; `depguard` in `.golangci.yml` enforces the layers (lower layers never import higher ones, siblings never import each other):

1. foundation: `apperr`, `clock`, `config`, `ids`, `item`, `netguard`, `scriptdocs`, `store` (only `store` imports `store/migrations`)
2. `sandbox`, `settings`
3. `source`
4. `feed`, `rss`, `worker`
5. `scheduler`, `trial`
6. `httpapi`, wired by `cmd/moonfeed`

A consumer that needs a peer's or a higher layer's behavior declares the narrow interface itself (`trial.SourceReader`, `trial.Executor`) and `cmd/moonfeed` injects the implementation; `httpapi` reaches workers and the scheduler only through callbacks and never holds the database handle. `sandbox` does not depend on `store`; it only knows the `Host` interface, so real runs and trial runs share one executor. In `web/src`, `api/` holds the request modules and wire types and imports no Solid or UI code (Biome `noRestrictedImports`).

## 4. Configuration (environment)

| Variable | Required | Notes |
| --- | --- | --- |
| `APP_PASSWORD` | yes | Admin password; the service refuses to start without it |
| `APP_URL` | yes | Public origin: feed URLs, `Origin` checks, cookie `Secure` |
| `PORT` | no | Default 8080 |
| `DATA_DIR` | no | Default `.data`; created with mode 0700 |
| `SESSION_SECRET` | yes | 32-byte hex, session signing |
| `ALLOW_PRIVATE_NETWORK` | no | `true` disables private-range blocking (development and tests) |

Matches the variables already in `secretspec.toml`. Deployment docs recommend `GOMEMLIMIT` (for example 256MiB) as a process-wide memory backstop.

## 5. Database schema

### 5.1 Conventions

- Every table is `STRICT` and has a UUID v7 `TEXT` primary key from the injected `NewID`. The database only enforces integrity: primary keys, NOT NULL, foreign keys, uniqueness. No `CHECK` constraints; business validation is in code.
- Timestamps are stored explicitly as `INTEGER` UTC Unix milliseconds in `*_at` columns and are never parsed from ids.
- Data read and written as a whole and never queried is stored as JSON `TEXT`.
- State tables hold the current situation and may change; record tables hold results and are written mostly by insert.
- Every physical connection sets its pragmas through the modernc DSN: `_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)`. `journal_mode=WAL` is set when the database is opened. Before migrating, verify that `PRAGMA foreign_keys` returns 1. The write pool has exactly one connection; reads use a separate pool.
- Permissions: `umask(0077)` at startup; the database file is created empty with mode 0600 before opening; existing files wider than 0600 are fixed with a warning.
- Forward-only migrations use Goose Go migrations: one numbered file per migration in `internal/store/migrations/` with a raw SQL constant, listed in order by `migrations.All()` and passed explicitly to the Goose provider; each runs in a transaction. Backups are manual.

### 5.2 Tables

| Table | Kind | Purpose |
| --- | --- | --- |
| `feeds` | state | A feed: user configuration |
| `feed_sources` | state | Where the feed's items come from; exactly one per feed |
| `feed_processors` | state | The feed's `process` script; absent row = no script |
| `feed_state` | state | Fetch schedule and latest fetch result |
| `tracked_items` | state | The tracked items of the latest successful fetch |
| `jobs` | state | Unfinished jobs |
| `output_items` | record | Processing results = items of the output RSS |
| `settings` | state | Global settings (one row) |

```sql
CREATE TABLE feeds (
  id            TEXT    PRIMARY KEY,
  name          TEXT    NOT NULL,
  channel_json  TEXT    NOT NULL,
  options_json  TEXT    NOT NULL,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_sources (
  id          TEXT    PRIMARY KEY,
  feed_id     TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  kind        TEXT    NOT NULL,
  value       TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_processors (
  id          TEXT    PRIMARY KEY,
  feed_id     TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  code        TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE feed_state (
  id               TEXT    PRIMARY KEY,
  feed_id          TEXT    NOT NULL UNIQUE REFERENCES feeds(id) ON DELETE CASCADE,
  next_fetch_at    INTEGER NOT NULL,
  last_fetch_at    INTEGER,
  last_success_at  INTEGER,
  last_error       TEXT
) STRICT;
CREATE INDEX feed_state_due ON feed_state(next_fetch_at);

CREATE TABLE tracked_items (
  id         TEXT    PRIMARY KEY,
  feed_id    TEXT    NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
  dedup_key  TEXT    NOT NULL,
  position   INTEGER NOT NULL,
  UNIQUE (feed_id, dedup_key)
) STRICT;
CREATE INDEX tracked_items_order ON tracked_items(feed_id, position);

CREATE TABLE jobs (
  id               TEXT    PRIMARY KEY,
  tracked_item_id  TEXT    NOT NULL UNIQUE REFERENCES tracked_items(id) ON DELETE CASCADE,
  input_json       TEXT    NOT NULL,
  claimed_at       INTEGER,
  created_at       INTEGER NOT NULL
) STRICT;
CREATE INDEX jobs_unclaimed ON jobs(id) WHERE claimed_at IS NULL;

CREATE TABLE output_items (
  id               TEXT    PRIMARY KEY,
  tracked_item_id  TEXT    NOT NULL UNIQUE REFERENCES tracked_items(id) ON DELETE CASCADE,
  status           TEXT    NOT NULL,
  item_json        TEXT    NOT NULL,
  error            TEXT,
  created_at       INTEGER NOT NULL,
  updated_at       INTEGER NOT NULL
) STRICT;

CREATE TABLE settings (
  id          TEXT    PRIMARY KEY,
  value_json  TEXT    NOT NULL,
  updated_at  INTEGER NOT NULL
) STRICT;
```

### 5.3 Columns

**feeds**

| Column | Meaning and use |
| --- | --- |
| `id` | Feed id; output URL `/feeds/{id}.xml` |
| `name` | Name the user gives the feed; admin UI and `ctx.feed.name` |
| `channel_json` | Channel info `{title, description, link, language, image}`; output RSS channel; changed only by the user |
| `options_json` | Per-feed overrides `{fetch_interval_min?, max_items?}`; missing keys use global settings |
| `created_at` / `updated_at` | Creation and last edit time |

**feed_sources** (one row per feed, inserted in the create-feed transaction)

| Column | Meaning and use |
| --- | --- |
| `feed_id` | Owning feed |
| `kind` | Source kind; core phase only `rss_url`. A later script source adds the kind `script` |
| `value` | `rss_url`: the upstream URL; `script`: the source script code. A kind needing several parameters parses `value` as JSON itself |
| `updated_at` | Last change |

All source reads go through `internal/source`, which interprets `kind`. Adding a source kind adds rows of a new kind; no table rebuild.

**feed_processors**

| Column | Meaning and use |
| --- | --- |
| `feed_id` | Owning feed; at most one row; no row means no process script (items are published unchanged) |
| `code` | The `process(item, ctx)` script; read when a worker claims a job |
| `updated_at` | Last save time |

**feed_state** (one row per feed, inserted in the create-feed transaction)

| Column | Meaning and use |
| --- | --- |
| `next_fetch_at` | Next fetch time; the scheduler picks due feeds by it; set to now on creation and on source changes |
| `last_fetch_at` | Last fetch attempt, successful or not |
| `last_success_at` | Last successful fetch; NULL means never |
| `last_error` | Last fetch failure; cleared by a successful fetch; shown in the feed list |

**tracked_items**

| Column | Meaning and use |
| --- | --- |
| `feed_id` / `dedup_key` | Identity of a tracked item within a feed, using the content fingerprint in section 7.3 |
| `position` | List position (from 0) in the latest successful fetch; RSS and the item page sort by it |

An item that leaves the tracked items loses its row; if it comes back it gets a new row and a new id.

**jobs**

| Column | Meaning and use |
| --- | --- |
| `id` | Job id; committing a result deletes by this id, so a late old job never touches a newer job |
| `tracked_item_id` | Tracked item; at most one job per item; cascades when the item stops being tracked |
| `input_json` | Upstream item at job creation (all item fields including `pubDate`); input for the script and the content of a failed result; never changed |
| `claimed_at` | Claim time; NULL means waiting; cleared on startup |
| `created_at` | Creation time |

**output_items**

| Column | Meaning and use |
| --- | --- |
| `id` | Output item id = RSS `<guid isPermaLink="false">` |
| `tracked_item_id` | Tracked item; at most one output per item; cascades when the item stops being tracked |
| `status` | `processed`, `filtered` or `failed` |
| `item_json` | `processed`: the validated, sanitized item returned by the script; `filtered` and `failed`: the job's upstream item (meaning given by `status`) |
| `error` | Error of a `failed` result; prepended to the description when rendering |
| `created_at` | Creation time; fallback for pubDate |
| `updated_at` | Last write; changes when a repeated failure updates in place |

**settings**: one row. `value_json` holds all global settings (section 15.3); code fills defaults and validates.

### 5.4 Invariants

| Invariant | Guaranteed by |
| --- | --- |
| Jobs and output items belong to the current tracked items | `tracked_item_id` foreign keys with `ON DELETE CASCADE` |
| At most one job and one output item per tracked item | `UNIQUE (tracked_item_id)` |
| A late old job never overwrites a newer one | commit deletes the job by id; zero rows means discard |
| Output items can always be ordered | every output item has a tracked item with a position |
| A job's input never changes | `input_json` is written only on insert |
| Every feed has a source and fetch state | inserted in the create-feed transaction |

### 5.5 Operations

Assumptions: one service instance; per feed, a fetch is mutually exclusive from request to commit inside the process; every write runs in a write transaction and rolls back on any failure.

- **Create feed**: check the form's source `(kind, value)` with one read; if it succeeds, insert `feeds`, `feed_sources` and `feed_state(next_fetch_at = now)` in one transaction.
- **Change source**: in one transaction update `feed_sources`; if `(kind, value)` actually changed, set `next_fetch_at = now`.
- **Save process script**: non-empty → upsert `feed_processors`; empty → delete the row. Jobs are not touched.
- **Successful fetch** (one write transaction):
  1. Read the feed's current `(kind, value)`; if missing or different from what the request started with, stop without changes.
  2. Compute the effective N and interval from the feed's current options and global settings; in Go, take the first N distinct dedup keys in list order.
  3. Delete tracked items outside the new set (cascading to jobs and output items).
  4. For each item: `INSERT ... ON CONFLICT(feed_id, dedup_key) DO UPDATE SET position = excluded.position RETURNING id`; always use the returned id afterwards.
  5. If the item has no job and either no output item or a `failed` one, insert a job with this fetch's upstream item. Existing jobs are not changed.
  6. Update `feed_state` (clear `last_error`, compute `next_fetch_at` from the effective interval).
- **Failed fetch** (one write transaction): compare `(kind, value)` the same way; only if unchanged, write `last_fetch_at`, `last_error` and `next_fetch_at`.
- **Claim**: a worker first takes an execution slot, then runs `UPDATE jobs SET claimed_at = :now WHERE id = (SELECT id FROM jobs WHERE claimed_at IS NULL ORDER BY id LIMIT 1) RETURNING ...`, and in the same transaction reads `feed_processors.code`, `feeds.name`, `feeds.channel_json` and `feed_sources` (for `ctx.feed`). Ordering by id is roughly first-in first-out; no rule depends on strict order.
- **Commit result** (one write transaction): `DELETE FROM jobs WHERE id = :job_id RETURNING tracked_item_id, input_json`. Zero rows → discard the result. Otherwise: an existing `failed` output plus a new failure → update only `item_json`, `error` and `updated_at`; anything else → delete the existing output item and insert a new one with a new id.
- **Startup**: clear every `claimed_at`; in an init transaction read the existing settings row, inserting defaults with a new id only when the table is empty; then start the scheduler and workers, keeping the stored `next_fetch_at`.
- **RSS**: in one read transaction, read `feeds` (no row → 404), then `SELECT ... FROM tracked_items AS t JOIN output_items AS o ON o.tracked_item_id = t.id WHERE t.feed_id = :feed_id AND o.status IN ('processed','failed') ORDER BY t.position`.
- **Admin UI**: fetch error = `feed_state.last_error`; failed-item marker = any `failed` output item; an item with a job shows "processing"; an item without a job and with a `failed` output shows its error and "waiting for the next fetch".

## 6. Item model and validation (internal/item)

### 6.1 Upstream item to item

gofeed mapping: `Title`, `Link`, `Description → description`, `Content → content`, `Authors[0].Name → author`, `Categories`, `PublishedParsed` (falling back to `UpdatedParsed`) → `pubDate`.

`pubDate` is valid when it parses, is after 1990-01-01 and is not later than now + 48 hours; it is formatted as RFC 3339. Otherwise it is an empty string.

Each run builds a fresh Lua table; missing string fields are `""` and `categories` is always a sequence.

### 6.2 Return value validation

| Rule | Result |
| --- | --- |
| Not a table (and not nil) | invalid: must return an item or nil |
| Field other than `title`, `link`, `description`, `content`, `author`, `categories`, `pubDate` | invalid: unknown field |
| String field not a string; `categories` not a string sequence | invalid: wrong field type |
| Missing field | treated as empty |
| `pubDate` neither RFC 3339 nor empty | invalid: invalid pubDate |
| `title` and `description` both empty | invalid |
| Invalid UTF-8 | invalid |
| `link` neither empty nor an absolute http(s) URL | invalid |
| Length: title 1000 chars, description 64 KiB, content 2 MiB, author 200, categories 50 entries of 100 chars | over the limit is invalid |
| `content`, `description` | sanitized with bluemonday after validation |

Unchanged output (empty script) and failed output use the same upstream item with the same sanitizing; they come from the host, not the script, so overlong fields are truncated instead of rejected.

**Sanitizing policy**: based on `UGCPolicy`, plus `figure`, `figcaption`, `picture`, `source[srcset]`, `img[srcset|loading]`; `a` gets `rel="noopener noreferrer"`; only http(s) and `data:image/*` URLs; `style`, `class` and event attributes removed.

## 7. Fetching and tracked items (internal/scheduler, internal/source, internal/feed)

### 7.1 Scheduling

- Loop: find due feeds; skip feeds already being fetched (in-process `inflight` set); at most 4 concurrent fetches. Then sleep until the nearest next fetch time, at most 30 seconds; creating a feed or changing its interval or source wakes the loop.
- Next fetch: `now + interval + jitter`, `jitter ∈ [0, min(interval/10, 5min))`, for both success and failure.
- New feed and changed source: next fetch = now. Changed interval: `max(now, last_fetch_at + new interval)`.

### 7.2 One fetch

1. `internal/source` reads the source by kind. `rss_url`: plain GET through the netguard client (no `If-None-Match` or `If-Modified-Since`); User-Agent, timeout and size limit come from the fetch settings; parse with gofeed.
2. Non-200, network error, parse failure or zero items: failed fetch (section 5.5).
3. Otherwise: the successful fetch transaction (section 5.5).

### 7.3 Dedup key

```
lowercase hex(sha256(link + "\x00" + title + "\x00" + body))
```

Use the full upstream strings before `item.Truncate`, without normalization. `body` is `content`, or `description` when `content` is empty. GUID, pubDate, author and categories do not affect identity.

## 8. Saving scripts

`PUT /api/feeds/{id}/processor {code}`:

1. Empty `code`: clear the script.
2. Otherwise compile first (syntax errors return their location), then run the top-level chunk under small limits (CPU 1M, memory 8 MiB, 1 second) to confirm a global `process` function exists ("process is missing" otherwise). The top-level chunk has no `ctx`.
3. Upsert. No job is touched and the worker is not woken.

## 9. Workers (internal/worker)

- A worker pool of 8 goroutines starts up front; an adjustable gate controls actual concurrency (default 2, applied immediately after a settings change). Idle workers sleep until woken, at most 30 seconds.
- Run: `claim → sandbox.Run(ctx(deadline = start + 120s), code, item, host) → classify → commit` (section 5.5). An empty script skips Lua and commits the job's item as `processed`.
- Classification: valid table → `processed`; `nil` → `filtered`; Lua error, resource limit or invalid return value → `failed` (content is the job's upstream item, plus the error).
- `ctx.log` output is buffered (at most 200 lines / 64 KiB per run, then "log truncated") and written to the service log in real runs; trial runs return it in the response. Execution records arrive in the finish milestone.
- A canceled parent context (shutdown) commits nothing; the job stays and runs again after restart.
- Graceful shutdown: on SIGTERM stop claiming, cancel the parent context (host network calls return immediately), wait at most 10 seconds.

## 10. Lua sandbox (internal/sandbox)

### 10.1 Runtime

- A golua Runtime cannot be shared across goroutines; every run creates a new one.
- The global environment is a fresh table with only `string`, `table`, `math`, `utf8` and the base function allowlist: `assert`, `error`, `ipairs`, `pairs`, `next`, `select`, `tonumber`, `tostring`, `type`, `rawequal`, `rawlen`, `rawget`, `rawset`.
- Not exposed: `pcall`/`xpcall`, `setmetatable`/`getmetatable`, `print`, `collectgarbage`, `coroutine`, `_G`, `string.dump`.
- `luaprobe` gains cases for the new allowlist entries, the absence of `string.dump`, and Lua 5.5 behaviour (read-only for-loop variables, `global` declarations).
- golua v0.4.1 bug: when compilation fails after parsing (for example assigning a read-only for-loop variable) it releases AST memory twice and panics if a memory limit is active. The sandbox therefore compiles outside the limited context (source size is capped at 256 KiB before compiling) and loads and runs the unit inside it. Every run also recovers panics and classifies them as `failed`. `luaprobe` keeps a test that fails once upstream fixes the bug.

### 10.2 Limits (code constants)

| Limit | Value | Implementation |
| --- | --- | --- |
| CPU | 50,000,000 steps | `HardLimits.Cpu` |
| VM memory | 64 MiB | `HardLimits.Memory`; large host-created strings call `RequireBytes` |
| Total time | 120 seconds | `HardLimits.Millis` + `context.WithDeadline` |
| fetch calls (fetch phase) | 10 (including browser) | counted in hostapi |
| llm calls (LLM phase) | 1 | counted in hostapi |
| Log | 200 lines / 64 KiB | truncated in hostapi |

golua checks its time limit only while executing VM instructions, so a blocked host function is not interrupted. Host network calls therefore always use the deadline `min(opts.timeout, setting timeout, deadline - now)`, covering DNS, connect, redirects and body reads.

### 10.3 Calling convention and errors

- Compile → run the top-level chunk → read the global `process` → call `process(item, ctx)`, keeping only the first return value → validate (6.2).
- The chunk is named `script`, so errors look like `script:12: ...`; the editor parses the line and highlights it.
- Resource limit errors are rewritten as "CPU step limit exceeded / memory limit exceeded / time limit exceeded (120 s)".
- Errors and logs go through `settings.Redactor` and are capped at 4 KiB.

### 10.4 Host interface

```go
type Host interface {
    Feed() FeedInfo
    // fetch phase
    Fetch(ctx context.Context, req FetchRequest) (*FetchResponse, error)
    // LLM phase
    LLM(ctx context.Context, req LLMRequest) (string, error)
}
```

## 11. Injected functions (internal/hostapi)

Ordinary failures return `nil, err` (a string); wrong argument types raise a Lua error.

### 11.1 Core: `ctx.log(...)`, `ctx.feed`

`ctx.log` converts arguments with `tostring` and joins them with spaces. `ctx.feed` is a fresh `{name, url, title, link}` per run: `url` is the source value for `rss_url` (nil for future non-URL kinds); `title` and `link` come from the channel info. Changes have no effect.

### 11.2 Fetch phase: `ctx.fetch(url, opts?)`

| Item | Rule |
| --- | --- |
| `url` | Absolute http(s) URL, otherwise `nil, "invalid url"` |
| `opts.method` | `GET` (default), `POST`, `HEAD` |
| `opts.headers` | string to string; `Host`, `Content-Length`, `Connection`, `Transfer-Encoding` ignored; User-Agent from settings by default |
| `opts.body` / `opts.timeout` | string / seconds (capped by the setting and the remaining time) |
| Returns | `{status, headers, body, url}`; header names lowercased, multiple values joined with `", "` |
| Non-2xx | returned normally |
| Failure | network error, timeout, egress policy rejection, size limit exceeded (not truncated), call limit exceeded |
| Redirects | at most 5, http(s) only, every hop checked by netguard |
| Encoding | textual media types are converted to UTF-8 with `charset.NewReader` (BOM, `Content-Type`, `<meta>`); others unchanged |

**Browserless** (`browser = true`): `nil, "browserless not configured"` when unset; GET only; the target IP is checked with netguard rules first; request `POST {endpoint}/content?token={token}` (confirm parameter names against the provider's docs); `status` prefers `X-Response-Code`; error messages strip the query string.

### 11.3 netguard

- `net.Dialer.Control` checks the IP actually dialed, covering redirects and DNS rebinding.
- Rejected: loopback, RFC 1918, `fc00::/7`, link-local, `100.64.0.0/10`, `0.0.0.0/8`, unspecified, multicast, broadcast, documentation ranges, and their IPv4-mapped IPv6 forms.
- `Transport.Proxy = nil`. `ALLOW_PRIVATE_NETWORK=true` disables the deny list.
- Used by upstream fetches, "Read from upstream", the create-feed check, trial sample reads and direct script fetches. The LLM and Browserless endpoints use a plain client.

### 11.4 Fetch phase: `ctx.extract`, `ctx.html.select`

- `extract`: readeck/go-readability → `{title, content, text, byline}`; `content` goes through the sanitizing policy and relative links become absolute. `nil, "no readable content"` when nothing is found.
- `html.select`: goquery; invalid selectors return `nil, err`; returns a sequence of `{text, html, attrs}` with outer HTML, at most 1000 elements.

### 11.5 LLM phase: `ctx.llm(prompt, opts?)`

- `nil, "llm not configured"` without base URL, key or model; at most one call per run.
- `POST {base}/chat/completions`; `messages = [system?, user]`; `max_tokens` from opts or the default, capped; `json=true` adds `response_format: {"type":"json_object"}` and the response is parsed into a table after stripping code fences.
- system + prompt at most 128 KiB; timeout `min(setting timeout, remaining time)`.
- Usage tracking and daily limits are deferred.

## 12. Trial runs (internal/trial)

1. `POST /api/feeds/{id}/trial/samples`: read the feed's current source ad hoc through `internal/source`, return the first 3 items in list order. No database writes, no `feed_state` update. A failed read returns the error.
2. `POST /api/feeds/{id}/trial/run {code, item}`: validate the `item` shape, run the draft once, return `{status, output, error, logs, usage}`; `output` goes through the same validation and sanitizing as real runs.
3. The frontend loads samples, then runs them one by one, showing each result as it arrives.

Trial runs have their own concurrency gate (1); a client disconnect cancels the context; the route's `WriteTimeout` is at least 130 seconds, other routes 30 seconds.

## 13. Cleanup (finish milestone)

Tracked items bound items, jobs and output items, so the core phase needs no cleanup. The finish milestone adds execution records (and their retention) together with the log page.

## 14. RSS output (internal/rss)

- Route `GET /feeds/{id}.xml`, no login, 404 when the feed does not exist. RSS 2.0 with the `content`, `dc` and `atom` namespaces.
- Channel: `title`/`link`/`description`/`language`/`image` from the channel info, plus `atom:link rel="self"` and `lastBuildDate`.
- Items: `processed` and `failed` output items in position order (query in 5.5). Each item renders:
  - `title`, `link`
  - `guid isPermaLink="false"`: output item id
  - `pubDate` (RFC 1123Z): the item's `pubDate`, or the output item's `created_at` when empty
  - `description`: the item's `description`, or the first 300 characters of the content's plain text when empty; failed items get the failure notice and latest error prepended
  - `content:encoded` (CDATA), `dc:creator`, `category`
- Response `ETag` is the sha256 of the rendered body, with 304 support; `Cache-Control: max-age=300`; `Content-Type: application/rss+xml; charset=utf-8`.

## 15. HTTP API (internal/httpapi)

### 15.1 Authentication and security

- `POST /api/login {password}`: sha256 both sides, then `subtle.ConstantTimeCompare`. On success set a signed cookie (`HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` over https, 30 days).
- Login failures are rate limited with a process-wide token bucket, 10 per minute.
- CSRF: mutating requests must be `Content-Type: application/json`; an `Origin` header must equal `APP_URL`.
- Everything under `/api/*` except `/api/login` needs a session; `/feeds/*`, `/healthz` and static assets do not.
- Security headers: `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`; admin CSP `default-src 'self'; frame-src 'self'; img-src * data:`.

### 15.2 Routes

| Method and path | Purpose |
| --- | --- |
| `POST /api/login`, `POST /api/logout`, `GET /api/session` | Session |
| `POST /api/upstream-info {kind, value}` | "Read from upstream": read the source and return channel info, no side effects |
| `GET /api/feeds`, `POST /api/feeds` | List (fetch error, failed-item marker, processing count, feed URL); create (checks a successful read first) |
| `GET/PATCH/DELETE /api/feeds/{id}` | Detail; edit name, source, channel info, interval, retention; delete |
| `GET /api/feeds/{id}/items` | Tracked items with their output items and jobs, in position order |
| `GET/PUT /api/feeds/{id}/processor` | Read or save the process script |
| `POST /api/feeds/{id}/trial/samples`, `POST /api/feeds/{id}/trial/run` | Trial runs |
| `GET/PUT /api/settings` | Settings (key and token masked) |
| `GET /api/script-docs` | Injected function docs for LLMs (Markdown, embedded; core phase: item fields, three endings, `ctx.log`, `ctx.feed`, sandbox rules; later phases extend it) |
| `GET /feeds/{id}.xml` | RSS |
| `GET /healthz` | Health check |
| `GET /*` | SPA assets; unknown paths return `index.html` |

Errors use `{ "error": { "code": "validation", "message": "...", "field": "url" } }`.

### 15.3 Settings

Masks show only the last 4 characters. In `PUT`, an omitted or `null` key/token means unchanged and an empty string means cleared. The settings service keeps an atomic snapshot, so modules see new values immediately after saving.

| Group | Key | Default | Validation |
| --- | --- | --- | --- |
| Global | `worker_concurrency` | 2 | 1–8 |
| | `min_fetch_interval_min` | 15 | ≥ 15 |
| | `default_fetch_interval_min` | 60 | ≥ minimum interval |
| | `default_retention` | 50 | 1–500 |
| Fetching | `user_agent` | `Moonfeed/<version>` | non-empty |
| | `timeout_sec` | 30 | 1–110 |
| | `max_body_bytes` | 5 MiB | 64 KiB–20 MiB |
| Browserless (fetch phase) | `endpoint` / `token` | empty (disabled) | URL / — |
| LLM (LLM phase) | `base_url` / `api_key` / `model` | empty | URL / — / — |
| | `timeout_sec` | 60 | 5–110 |
| | `default_max_tokens` / `max_tokens_cap` | 512 / 4096 | 1–32768, default ≤ cap |

## 16. Frontend (web/)

### 16.1 Project

- Vite 8 + `@solidjs/vite-plugin` + TypeScript 7 + `solid-js`/`@solidjs/web` 2 + `@solidjs/router` 2.
- Tailwind CSS 4 + daisyUI 5; use daisyUI component classes and Tailwind utilities, with as little custom CSS as possible.
- i18n: Chinese and English UI. Message catalogs are typed TypeScript objects (`zh` and `en` with the same keys); the language defaults to the browser language, can be switched in the UI and is remembered in localStorage. Server error messages stay English; the UI translates by `error.code` and falls back to the message.
- In development Vite runs on port 5173 (matching `APP_URL`) and proxies `/api` and `/feeds` to 8080.
- Builds to `web/dist`, embedded by `web/embed.go` (`//go:embed all:dist`). `web/dist/` is ignored by git; on a fresh clone run `pnpm --dir web build` before Go builds or tests, because `go:embed` needs it.
- devenv adds a `build` script; `devenv up` starts Vite and the Go service (environment injected by secretspec).

### 16.2 Pages

| Route | Content |
| --- | --- |
| `/login` | Password login |
| `/` | Feed list: health stats, search, "needs attention" filter; cards with name, fetch error, failed-item marker, processing count, copy feed URL; create |
| `/feeds/new` | Form (source URL, "Read from upstream", channel info, interval, retention) |
| `/feeds/:id`, `/feeds/:id/script`, `/feeds/:id/settings` | Header (health, output RSS URL, fetch times, last error) and route tabs **Items**, **Script**, **Settings** (the same form plus delete); the finish milestone adds **Logs** |
| `/settings` | Settings |

The shell has a sidebar (a modal menu on small screens) with language, light/dark/system theme and logout; success feedback uses toasts.

**Items**: an item with a job shows "processing"; otherwise its output status, and failed items show their latest error and "waiting for the next fetch".

**Script page**: CodeMirror on the left (Lua highlighting, error line highlighting, draft autosaved to localStorage, "unsaved draft" notice, Ctrl/⌘+S saves); on the right the injected function docs (rendered from the embedded Markdown of `GET /api/script-docs`, with a **Copy** button that copies the raw Markdown for the user's LLM); below, a "Trial run" button and up to 3 side-by-side results (title, link, description, pubDate; content previewed in `<iframe sandbox srcdoc>`); a sticky "Save" bar at the bottom. Saving an empty script asks for confirmation.

### 16.3 Requests

A thin `api.ts`: one error format, redirect to login on 401. Page data uses Solid 2's async primitives; no state management library.

## 17. Testing

| Layer | Content | Method |
| --- | --- | --- |
| Unit | dedup keys, tracked-item computation, pubDate validity, return value validation (core.feature examples), sanitizing policy, netguard IP table, RSS golden files | table-driven |
| Store | successful fetch transaction (delete outside set, positions, dispatch rule, UPSERT keeps ids, rollback); source change race; no double claims; commit by job id (old job after re-entry); output write rules; startup recovery; feed delete cascade | in-memory SQLite |
| Sandbox | allowlist and Lua 5.5 behaviour (extend `luaprobe`), resource limit classification, error line numbers | golua |
| End-to-end | every core.feature scenario | `internal/e2e`: Fake Clock, mocked `NewID`, fake upstream, gofeed parses the output as a reader would |
| Host functions (later phases) | fetch, Browserless, LLM | fake `http.RoundTripper` on the injected client (no sockets), with separate cases for rejection |
| Frontend | `biome check`, `tsc`; behaviour tests that render the whole app at a URL and drive it like a user (login, feed list, create/edit/delete, items, script editor and trial, settings, preferences) | Vitest + happy-dom + Testing Library in `web/test/`, API modules mocked in `web/test/setup.ts`; no real browser binaries |

`devenv shell -- tests` has a 30-second timeout, so end-to-end tests use the Fake Clock and never wait for real time.

## 18. Milestones

Every milestone ends with `devenv shell -- check` and `devenv shell -- tests` passing.

- **M0 Upgrade**: `devenv.nix` uses `go_1_27`; `go.mod` moves to `go 1.27` and golua v0.4.1; golangci-lint as a Go tool; extend `luaprobe`.
- **M1 Core business**: config, clock, ids, store (schema 5.2), netguard, source (`rss_url`), feed, scheduler, item, sandbox, hostapi (log, feed), worker, trial, settings (global, fetching), rss, httpapi; `/api/script-docs` (core content); frontend login, feed list and form, items page, script page, zh/en i18n. Acceptance: every core.feature scenario.
- **M2 Fetch**: `ctx.fetch` (encoding, egress policy, Browserless), `ctx.extract`, `ctx.html.select`, Browserless settings, redaction.
- **M3 LLM**: LLM settings, `ctx.llm` (with json).
- **M4 Finish**: execution records and log page, cleanup, deployment docs (reverse proxy, `GOMEMLIMIT`, permissions).

## 19. Risks

| Risk | Mitigation |
| --- | --- |
| golua is alpha and just moved to Lua 5.5 | `luaprobe` regression tests; `GOMEMLIMIT` backstop; strict allowlist; compile outside limits and recover panics (10.1) |
| Large host allocations escape VM memory accounting | `RequireBytes` for bodies, global size limit |
| Full fetches cost bandwidth and upstream load | 15-minute minimum interval; add conditional requests if needed |
| Persistently failing items rerun on every successful fetch | no external cost in the core phase; reconsider a limit after the LLM phase |
| Feeds listing oldest items first | the rules keep the oldest N; visible on the items page |
| An item that leaves and re-enters the tracked items is reprocessed with a new GUID | accepted |
| Some OpenAI-compatible services reject `response_format` | clear error; the script degrades |
