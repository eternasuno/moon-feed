---
name: moonfeed-spec
description: Moonfeed business rules, specification and detailed design. Load before implementing, changing or reviewing Moonfeed behavior (subscriptions, scripts, runs, scheduling, cache, ctx functions, output RSS, settings, HTTP API, frontend) or its tests.
---

# Moonfeed specification

Moonfeed is a self-hosted, single-user RSS post-processing service. Subscriptions are configuration only; each Lua 5.5 script selects any number of them, runs on its interval over a live fetch of their first N items, may fetch pages, extract articles or call an LLM, and publishes a complete RSS feed. Scripts reuse expensive results through a per-script cache.

## References

- [core.feature](references/core.feature): core business rules in Gherkin; highest priority; mirrored by the in-process scenarios in `internal/scenario`.
- [Specification](references/feed-moon.md): rule summary, scope, stack, script API, output, settings, security, and what is not implemented.
- [Detailed design](references/design.md): packages, database schema, runner, cache, API, frontend, testing layers, risks.

On conflict, core.feature wins, then the specification, then the design. Read only the parts relevant to the task:

- Subscriptions, scheduling, live fetching, run input, fingerprints: the matching core.feature rules; specification sections 3 and 4; design sections 5, 6, 9 and 11.
- Return value validation, output rendering, saving scripts, trial runs, run history: the matching core.feature rules; specification sections 5 and 7; design sections 5, 7, 9 and 10.
- Injected functions (`ctx.fetch`, `ctx.extract`, `ctx.html.select`, `ctx.llm`, `ctx.cache`), egress policy, execution limits: specification sections 6 and 9; design sections 7, 8 and 12.
- Settings, secrets, HTTP API, frontend: specification section 8; design sections 13 and 14.
- Tests: design section 15 (fast tests and the end-to-end layer).
- Adding a feature: check specification section 10 first; update the specification and design together with the code.

## Invariants to verify when changing runs, cache or output

- The run snapshot is read in one transaction; nothing stays open during fetches or Lua.
- Any subscription fetch failure or invalid return value fails the whole run and keeps the previous output.
- Publishing, the success status, the cache sweep and the run-history record commit together; configuration changed during a run does not block the commit; a script deleted meanwhile leaves no rows.
- Database errors are fatal and never retried; keep corner cases simple as long as stored data stays correct.
- Failed runs keep their cache writes; trial runs never write the cache, the output or the run history (LLM usage is still counted).
- Secrets (Browserless token, LLM API key) are masked in the API and redacted from logs and errors.

## Verify

Run `devenv shell -- check` and `devenv shell -- tests`; for changes to user journeys also `devenv --profile e2e shell -- e2e`, and `devenv shell -- lua-test` when touching golua behavior. When rules change, update core.feature and the scenarios together, and state which boundaries remain unverified.
