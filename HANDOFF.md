# Handoff: M1 (core business) in progress

Date: 2026-12-01. Read `AGENTS.md` and `.agent/skills/moonfeed-plan/` (core.feature > feed-moon.md > design.md) first.

## Status

- **M0 done** (commit `a500171`): Go 1.27 (nixpkgs 1.27.3), golua v0.4.1, golangci-lint v2 as a Go tool in `golangci-lint.mod` (`check` runs it plus Biome), extended `internal/luaprobe`.
- **M1 partially done**: all backend packages except the HTTP layer and `main`, and the whole frontend. `devenv shell -- check` and `devenv test` pass. The final M1 commit should happen only after every core.feature scenario has an end-to-end test.

## User decisions for the MVP (recorded in design.md)

1. MVP = M0 + M1. Acceptance is every core.feature scenario. `ctx.fetch`/LLM come later.
2. golangci-lint is managed by Go (`go tool -modfile=golangci-lint.mod golangci-lint run ./...`), so CI only needs Go and pnpm.
3. Script docs (`internal/scriptdocs/scriptdocs.md`, served at `GET /api/script-docs`) ship in M1. The Script tab renders them and has a copy button for the user's LLM.
4. Admin UI in Chinese and English (typed catalogs in `web/src/i18n/messages/*.ts`; server errors stay English and are translated by `error.code`).
5. Signed stateless session cookie; logout only clears the cookie.
6. Tailwind CSS 4 + daisyUI 5, built-in classes, minimal custom CSS.
7. Commit once per milestone after `check` and `devenv test` pass (this handoff commit was requested explicitly).
8. No frontend component or browser E2E tests for now.

## Done (backend, `internal/`)

| Package | Content |
| --- | --- |
| `apperr` | Error codes → HTTP status (`validation`, `not_found`, `upstream`, `script`, …) |
| `clock`, `ids` | `Clock` (Real/Fake with `Advance`), `NewID` (UUID v7, `ids.Sequence()` for tests) |
| `config` | Env parsing (design §4) |
| `store` | SQLite open (flock, 0600/0700, pragmas, WAL, one-connection write pool), migrations, `WriteTx`/`ReadTx` |
| `item` | `Item`, `Validate` (core.feature examples), `PubDate`, `Truncate`, `Sanitize`, `PlainText` |
| `netguard` | Egress-policy `http.Client` (dial-time IP check, redirect limits) |
| `source` | `Validate`, `Reader.Read` (plain GET, gofeed, errors as `apperr.Upstream`) |
| `settings` | Defaults, validation, single-row service with atomic snapshot |
| `feed` | Types, `ValidateInput`, CRUD and views (`repo.go`), dedup/tracking (`dedup.go`), `DueFeeds`/`ApplySuccess`/`ApplyFailure` (`fetch.go`) |
| `sandbox` | golua runner: allowlist, limits, `ctx.log`/`ctx.feed`, result classification, `Check` |
| `worker` | Claim/commit transactions, adjustable concurrency gate, `Recover`, `RunOne` |
| `scheduler` | Due-feed loop, per-feed in-flight exclusion, ≤4 concurrent fetches, `FetchDue` |
| `trial` | `Samples`, `Run` (gate of 1, sanitized output, no writes) |
| `rss` | `Render` RSS 2.0 (golden test, parsed back with gofeed) |
| `scriptdocs` | Embedded LLM-facing script reference |

Frontend (`web/`): Vite 8 + Solid 2 + Tailwind/daisyUI shell, `api.ts`, i18n, login, settings, feed list, feed form (Read from upstream, delete), Items tab, Script tab (CodeMirror 6 Lua, drafts in localStorage, error-line highlight, docs + copy, sequential trial runs). `web/embed.go` embeds `web/dist` (`pnpm --dir web build`). The frontend was smoke-tested only against mocked APIs.

## Remaining for M1

1. **`internal/httpapi`** — skeleton exists: `server.go` (Deps, route table), `respond.go` (JSON/error helpers), settings/script-docs/health/API-404 handlers in `handlers.go`. Still stubs (`notImplemented`):
   - `auth.go` (one owner): `POST /api/login` (sha256 + `subtle.ConstantTimeCompare`, HMAC-signed cookie with `Config.SessionSecret`, 30 days, `HttpOnly`, `SameSite=Lax`, `Secure` when `APP_URL` is https), logout, `GET /api/session` (401 when absent), login token bucket 10/min (`loginLimiter` via Clock), `requireSession`, `checkCSRF` (mutating requests need `Content-Type: application/json`; `Origin`, when present, must equal `APP_URL`), `securityHeaders` (design §15.1), `handleRSS` (`/feeds/{id}.xml`, `rss.Render`, sha256 ETag + 304, `Cache-Control: max-age=300`, `application/rss+xml; charset=utf-8`, 404), `staticHandler` (SPA from `Deps.Static`, unknown paths → `index.html`).
   - `handlers.go` (another owner): upstream-info (`Reader.Read` → channel), feeds list/create (validate, one upstream read, `Feeds.Create`, `OnScheduleChanged`) /get/patch (`OnScheduleChanged`)/delete, items, processor get/put (`Checker.Check` then `Feeds.SaveProcessor`), trial samples/run (extend the write deadline to ≥130 s with `http.ResponseController`), feed JSON = `feed.Feed` + `feed_url` (`APP_URL/feeds/{id}.xml`). The route/JSON contract is the table in design §15.2 plus this file. Settings JSON is `{"global":{...},"fetch":{...}}`.
2. **`cmd/moonfeed/main.go`**: config → `store.Open` → `settings.Load` → `feed.Repo` (Jitter with math/rand/v2) → `netguard.NewClient(cfg.AllowPrivate)` → `source.Reader` → `sandbox.Runner{}` → `worker.Pool` (`Recover` before `Start`) → `scheduler.Scheduler` (`OnDispatch: pool.Notify`) → `trial.Service` → `httpapi.New` (Static = `fs.Sub(web.Dist, "dist")`) → `http.Server` (Read/Write timeouts 30 s) → SIGTERM: stop the server, cancel, `Wait` ≤10 s. `umask(0077)` at startup; slog JSON logs.
3. **devenv**: a `build` script (`pnpm --dir web build && go build ./cmd/moonfeed`) and `processes` for `devenv up` (Vite + Go service with secretspec env), design §16.1.
4. **`internal/e2e`**: one test per core.feature scenario (Fake clock, `ids.Sequence`, httptest upstream with `AllowPrivate`, `scheduler.FetchDue`, `worker.RunOne`, the `httpapi` handler for HTTP-visible behavior, gofeed parsing the output RSS).
5. **Independent review** of the integrated backend (transactions, auth/CSRF, late-job handling), then the full `check` + `devenv test`, then the M1 commit.

## Notes and risks

- golua v0.4.1 panics when compilation fails after parsing under a memory limit; the sandbox compiles outside the limits and recovers panics (`luaprobe` has a test that fails once upstream fixes it).
- golua cannot interrupt a running VM from Go: cancellation takes effect at the time limit (`min(120 s, ctx deadline)`), so shutdown may wait for running scripts up to the 10 s shutdown window, then leaves their jobs claimed for `Recover`.
- `ReadTx` uses the read pool but does not enforce read-only.
- The sanitizer drops a whole `srcset` attribute when any candidate URL is not allowed.
