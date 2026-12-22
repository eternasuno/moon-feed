---
name: moonfeed-spec
description: Moonfeed business rules, specification and detailed design. Load before implementing, changing or reviewing Moonfeed behavior (feeds, scripts, runs, scheduling, cache, ctx functions, output RSS, settings, HTTP API, frontend) or its tests.
---

# Moonfeed specification

Moonfeed is a self-hosted, single-user RSS post-processing service. Feeds configure upstream sources. Each active Lua 5.5 script runs on its interval and can fetch the first N items from any number of selected feeds, fetch web pages, extract articles or call an LLM. Each successful scheduled run publishes a complete RSS feed. Scripts reuse expensive results through a per-script cache.

## References

- [core.feature](references/core.feature): core business rules in Gherkin; highest priority; mirrored by the in-process scenarios in `internal/scenario`.
- [Specification](references/feed-moon.md): rule summary, scope, stack, script API, output, settings, security, and what is not implemented.
- [Detailed design](references/design.md): packages, database schema, runner, cache, API, frontend, testing layers, risks.

On conflict, core.feature wins, then the specification, then the design. Read only the parts relevant to the task:

- Feeds, scheduling, pause and resume, live fetching, run input, item IDs: the matching core.feature rules; specification sections 3 and 4; design sections 5, 6, 9 and 11.
- Return value validation, output rendering, saving scripts, trial runs, run history: the matching core.feature rules; specification sections 5 and 7; design sections 5, 7, 9 and 10.
- Injected functions (`ctx.feeds`, `ctx.log`, `ctx.cache`, `ctx.hash`, `ctx.sleep`, `ctx.http.*`, `ctx.html.*`, `ctx.json.*`, `ctx.time.*`, `ctx.llm.*`), egress policy, execution limits: specification sections 6 and 9; design sections 7, 8 and 12.
- Settings, secrets, HTTP API, frontend: specification section 8; design sections 13 and 14.
- API tokens and the external API: design section 13. Update `internal/apidocs/apidocs.md` with any external route or wire change. The route coverage test checks that the skill lists every external route.
- Tests: design section 15 (fast tests and the end-to-end layer).
- Adding a feature: check specification section 10 first; update the specification and design together with the code. When the script API changes, also update the user- and LLM-facing script docs `internal/scriptdocs/scriptdocs.md`, keeping one section per `ctx` group.

## Invariants to verify when changing runs, cache or output

- Claim the scheduled job and read the code, selected feeds and effective limits in one transaction. Close it before fetching or running Lua.
- Any feed fetch failure or invalid return value fails the whole run and keeps the previous output.
- Finish only if the running job still owns the run ID. In one transaction, update the job, record run history and, on success, sweep the cache and replace the output if its content changed. Use the current script status and interval to schedule the next run. Recovery uses the same finish path.
- Expected conditions (missing rows, a script deleted during its run, values too large for SQLite) are handled with guarded SQL and row counts, never as database errors: a finish whose run ID no longer matches writes nothing and logs it; an oversized output fails the run (previous output kept); an oversized cache value is not stored. Unexpected database errors are never retried: HTTP requests return 500, background work exits the process. Keep corner cases simple as long as stored data stays correct.
- Failed runs keep their cache writes; trial runs never write the cache, the output or the run history (dispatched LLM calls are still recorded).
- Secrets (Browserless token, LLM API key, RSS auth password) are masked in the API and redacted from logs and errors; script runs never receive the RSS credentials.

## Invariants to verify when changing HTTP routes or authorization

- One listener serves all areas. `/rss/`, `/api/` and `/external/` are reserved and stay outside the SPA fallback.
- Outputs are public or HTTP Basic only. `/api/` uses session and CSRF checks, with password and CSRF for login. `/external/` uses bearer token authorization only.
- Output URLs and RSS self links use `APP_URL`.

## Verify

Run `devenv shell -- check` and `devenv shell -- tests`; for changes to user journeys also `devenv --profile e2e shell -- e2e`. When rules change, update core.feature and the scenarios together, and state which boundaries remain unverified.
