# Moonfeed development plan

Moonfeed is a self-hosted, single-user RSS post-processing service. Subscriptions are configuration only; each Lua 5.5 script selects any number of them, runs on its interval over a live fetch of their first N items, and publishes a complete RSS feed. Scripts reuse expensive results through a per-script cache.

## Read the plan by task

- [core.feature](references/core.feature): core business rules in Gherkin; highest priority and the core-phase acceptance tests.
- [Specification](references/feed-moon.md): rule summary, scope, stack, milestones, deferred features.
- [Detailed design](references/design.md): packages, database schema, runner, cache, API, frontend, testing layers.

On conflict, core.feature wins, then the specification, then the design. Read only the parts relevant to the task.

- Subscriptions, scheduling, live fetching, run input, fingerprints: the matching core.feature rules; specification sections 3 and 4; design sections 5, 6, 9 and 11.
- Return value validation, output rendering, saving scripts, trial runs: the matching core.feature rules; specification sections 5 and 7; design sections 7, 9 and 10.
- Injected functions, cache, egress policy, execution limits: specification sections 6 and 9; design sections 7, 8 and 12.
- Settings, LLM, HTTP API, frontend: specification section 8; design sections 13 and 14.
- Tests: design section 15 (fast tests and the end-to-end layer).
- Advancing a milestone or acceptance: specification section 10, design section 16, then core.feature.

## Execute and verify

1. Inspect existing code and tests; identify the milestone and the user-visible results in scope. Code written for the previous job model is to be deleted and rewritten, not adapted. Review requests deliver findings, evidence and suggestions; implementation requests change only what was authorized.
2. When changing runs, cache or output, verify: the snapshot is read in one transaction and nothing stays open during fetches or Lua; any fetch failure or invalid return value fails the whole run and keeps the previous output; publishing, the success status and the cache sweep commit together (configuration changed during a run does not block the commit; a script deleted meanwhile leaves no rows); database errors are fatal and never retried; keep corner cases simple as long as stored data stays correct; failed runs keep their cache writes; trial runs never write the cache or the output.
3. Run `devenv shell -- lua-test` for the Lua prototype, and `devenv shell -- check` plus `devenv shell -- tests` for existing code; once the e2e profile exists, also `devenv --profile e2e shell -- e2e`. After implementing a milestone, check the core.feature scenarios and state which boundaries remain unverified.
4. Keep languages and dependencies on the latest stable versions; do not pin old versions.

Milestone 0 (Go 1.27, golua v0.4.1, golangci-lint as a Go tool) is done. M1 (core business), M2 (fetch), M3 (LLM) and M4 (finish) are implemented; remaining ideas are in the specification's deferred table.
