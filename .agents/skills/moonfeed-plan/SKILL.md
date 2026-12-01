---
name: moonfeed-plan
description: Use when reviewing or implementing the Moonfeed MVP — feed management, fetching and tracked items, the job queue, Lua scripts, trial runs, RSS output, the database schema, external fetching and LLM calls.
---

# Moonfeed development plan

Moonfeed is a self-hosted, single-user RSS post-processing service. Each feed may have a Lua 5.5 process script that handles the first N upstream items (the tracked items) and produces an RSS feed for readers.

## Read the plan by task

- [core.feature](references/core.feature): core business rules in Gherkin; highest priority and the core-phase acceptance tests.
- [Specification](references/feed-moon.md): rule summary, scope, stack, milestones, deferred features.
- [Detailed design](references/design.md): packages, database schema, transactions, API, tests.

On conflict, core.feature wins, then the specification. Read only the parts relevant to the task.

- Feeds, sources, fetching, tracked items, dispatch, RSS output: the matching core.feature rules; specification sections 4 and 7; design sections 5, 7 and 14.
- Running jobs, saving scripts, return value validation, trial runs: the matching core.feature rules; specification sections 4 and 5; design sections 6, 8, 9, 10 and 12.
- Injected functions, egress policy, execution limits: specification sections 6 and 9; design sections 10 and 11.
- Settings and LLM: specification section 8; design sections 11.5 and 15.
- Reviewing the design, advancing a milestone or end-to-end acceptance: specification section 10, design sections 17 and 18, then core.feature.

## Execute and verify

1. Inspect existing code and tests; identify the milestone and the user-visible results in scope. Review requests deliver findings, evidence and suggestions; implementation requests change only what was authorized.
2. When changing fetching, job execution or output, verify: tracked-item updates and dispatch happen in one transaction; the dispatch rule is "no job, and no output item or a failed one"; results commit only if deleting the job by id affects a row; runs use the feed's current process script and saving a script never touches jobs; failures are not retried; the GUID is the output item id and pubDate is the item's pubDate or the output item's creation time.
3. Run `devenv shell -- lua-test` for the Lua prototype, and `devenv shell -- check` plus `devenv shell -- tests` for existing code. After implementing a milestone, check the core.feature scenarios and state which boundaries remain unverified.
4. Keep languages and dependencies on the latest stable versions; do not pin old versions.

Milestones M0 (Go 1.27, golua v0.4.1, golangci-lint as a Go tool) and M1 (core business, every core.feature scenario covered by `internal/e2e`) are implemented. Judge later milestones by what the repository actually implements. Follow AGENTS.md: keep the project minimal, and keep tests free of disk, network, sockets and real-time waits.
