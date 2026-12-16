# AGENTS.md

Moonfeed: a self-hosted, single-user RSS post-processing service. Go + SQLite backend, golua (Lua 5.5) script sandbox, SolidJS 2 frontend embedded into one Go binary.

## Environment

- The toolchain comes from devenv (`devenv.nix`); run tools through it, e.g. `devenv shell -- go test ./...`. direnv loads it automatically via `.envrc`.
- Local environment variables are declared in `secretspec.toml` and stored in `.env` (gitignored) by SecretSpec. Never commit `.env` or real secrets.
- The single HTTP listener binds all interfaces at `PORT` (default `8080`). Dev proxies and tests target `127.0.0.1`.
- The frontend lives in `web/` and uses pnpm (`pnpm --dir web ...`). `web/dist/` is not committed but is embedded by Go: on a fresh clone run `pnpm --dir web install && pnpm --dir web build` before Go builds, lint or tests. `devenv up` only needs `pnpm --dir web install`: its backend runs with the `dev` build tag (`web/embed_dev.go`), which embeds nothing and leaves the SPA to Vite.

## Commands

| Purpose | Command |
| --- | --- |
| Lint Go and frontend (golangci-lint, Biome, `tsc`) | `devenv shell -- check` |
| Fast tests: Go (`-race`, 30 s timeout) and Vitest | `devenv shell -- tests` |
| End-to-end tests: Playwright against the built binary (opt-in profile) | `devenv --profile e2e shell -- e2e` |
| Frontend tests only | `pnpm --dir web test` |
| Development: API (:8080), app via Vite HMR (:5173) | `devenv up` |
| Frontend lint autofix | `pnpm --dir web exec biome check --write` |

Run `check` and `tests` before declaring a change done; also run `e2e` for changes that affect a user journey. Report failures with their output instead of weakening tests or lint config.

## Testing layers

Put each behavior in the cheapest layer that proves it (details in the `moonfeed-spec` design, section 15).

- **Fast tests** (`tests`): rules, edge cases, races and error mapping. They must run anywhere (CI included) without the external environment; core.feature scenarios run in-process in `internal/scenario` with a fake clock and fake upstream transport.
- Run native worker tests with `go test -tags workerprocess ./internal/worker/` and disk-backed store tests with `go test -tags native ./internal/store/`.
- **End-to-end tests** (`e2e`): Playwright in `web/e2e/` drives the real binary in headless Chromium from nixpkgs, with a temporary disk database and a local fixture server (`web/e2e/fixtures/server.ts`); never the internet. Only user journeys across the SPA, HTTP API, runner and SQLite that fast tests cannot connect. `@playwright/test` must equal the nixpkgs `playwright-driver` version.

## Layout

- `cmd/moonfeed/`: entry point (composition root: config, store, services, admin and RSS HTTP servers).
- `internal/`: Go packages; `internal/luaprobe/` holds the golua regression tests (run by `tests`).
- `web/`: SolidJS app; `src/` must not import from `test/` or `e2e/`, and `src/api/` (request modules and wire types) must not import Solid or UI code. `web/test/` holds Vitest + happy-dom behaviour tests that render the whole app via `test/render.tsx` with API modules mocked in `web/test/setup.ts`; `web/e2e/` holds the Playwright tests.
- Module path: `github.com/eternasuno/moon-feed`.

## Go conventions

- golangci-lint v2 is a Go tool declared in `go.mod` (`go tool golangci-lint`, run by `check`; no separate install needed). Config `.golangci.yml`: functions ≤ 40 lines / 40 statements, non-test files ≤ 400 lines excluding comments and blank lines, cognitive complexity ≤ 10, `depguard` package layering (the layers in the `moonfeed-spec` design, section 3; consumers declare the interfaces they need), `errorlint`, `gosec`, `bodyclose`, `sqlclosecheck`, `rowserrcheck`, `revive` rules. Test files are exempt from `errcheck`, `funlen`, `gocognit`, `gosec`.
- Format with `gofmt`. Pass `context.Context` as the first argument.
- Inject time and id generation (`Clock`, `NewID`) instead of calling `time.Now` or `uuid.NewV7` directly in business code, so tests stay deterministic.
- Fast Go tests: no disk, network, sockets or external services, and no sleeping on real time. Inject side-effecting dependencies (clock, IDs, HTTP client transport, in-memory SQLite) and fake them; frontend tests mock the API request modules. The suite has a 30-second timeout.

## SQLite conventions

- Every table is `STRICT` with a UUID v7 `TEXT` primary key; timestamps are explicit `INTEGER` UTC milliseconds.
- No `CHECK` constraints: business validation belongs in Go. The database only enforces primary keys, NOT NULL, foreign keys and uniqueness.
- Data read and written as a whole goes into JSON `TEXT` columns.
- Multi-step writes run in one transaction. Schema changes add a new numbered Goose Go migration in `internal/store/migrations/` (registered in `All()`); never edit an existing migration or require recreating the database. Cover upgrades of existing data with a store test.

## Frontend conventions

- Biome (`web/biome.json`): single quotes, semicolons, trailing commas (es5), 80 columns, `Array<T>` syntax, no nested ternaries, functions ≤ 40 lines, files ≤ 300 lines, cognitive complexity ≤ 10, Solid rules enabled.
- No Node.js modules in `src/`; no state management library.

## Dependencies

- Use the latest stable versions of Go, libraries and npm packages; do not pin old versions.
- Check the repository's dependency files before assuming a library is available.

## Git

- Do not commit or push unless asked.
- Keep unrelated changes out of a commit.
