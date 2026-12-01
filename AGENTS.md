# AGENTS.md

Moonfeed: a self-hosted, single-user RSS post-processing service. Go + SQLite backend, golua (Lua 5.5) script sandbox, SolidJS 2 frontend embedded into one Go binary.

## Environment

- The toolchain comes from devenv (`devenv.nix`); run tools through it, e.g. `devenv shell -- go test ./...`. direnv loads it automatically via `.envrc`.
- Local environment variables are declared in `secretspec.toml` and stored in `.env` (gitignored) by SecretSpec. Never commit `.env` or real secrets.
- The frontend lives in `web/` and uses pnpm (`pnpm --dir web ...`).

## Commands

| Purpose | Command |
| --- | --- |
| Lint Go and frontend | `devenv shell -- check` |
| All Go tests (`-race`, 30 s timeout) | `devenv test` |
| golua prototype tests | `devenv shell -- lua-test` |
| Frontend lint autofix | `pnpm --dir web lint:fix` |

Run `check` and `devenv test` before declaring a change done. Report failures with their output instead of weakening tests or lint config.

## Layout

- `cmd/moonfeed/`: entry point (planned).
- `internal/`: Go packages; `internal/luaprobe/` holds the golua regression tests.
- `web/`: SolidJS app; `src/` must not import from `test/`.
- Module path: `github.com/eternasuno/moon-feed`.

## Go conventions

- golangci-lint v2 is a Go tool pinned in `golangci-lint.mod` (run by `check`; CI needs only Go). Config `.golangci.yml`: functions ≤ 40 lines / 40 statements, cognitive complexity ≤ 10, `errorlint`, `gosec`, `bodyclose`, `sqlclosecheck`, `rowserrcheck`, `revive` rules. Test files are exempt from `errcheck`, `funlen`, `gocognit`, `gosec`.
- Format with `gofmt`. Pass `context.Context` as the first argument.
- Inject time and id generation (`Clock`, `NewID`) instead of calling `time.Now` or `uuid.NewV7` directly in business code, so tests stay deterministic.
- Tests must not sleep on real time; the suite has a 30-second timeout.

## SQLite conventions

- Every table is `STRICT` with a UUID v7 `TEXT` primary key; timestamps are explicit `INTEGER` UTC milliseconds.
- No `CHECK` constraints: business validation belongs in Go. The database only enforces primary keys, NOT NULL, foreign keys and uniqueness.
- Data read and written as a whole goes into JSON `TEXT` columns.
- Multi-step writes run in one transaction; schema changes are forward-only migrations.

## Frontend conventions

- Biome (`web/biome.json`): single quotes, semicolons, trailing commas (es5), 80 columns, `Array<T>` syntax, no nested ternaries, functions ≤ 40 lines, files ≤ 300 lines, cognitive complexity ≤ 10, Solid rules enabled.
- No Node.js modules in `src/`; no state management library.

## Dependencies

- Use the latest stable versions of Go, libraries and npm packages; do not pin old versions.
- Check the repository's dependency files before assuming a library is available.

## Git

- Do not commit or push unless asked.
- Keep unrelated changes out of a commit.
