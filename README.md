# Moonfeed

Moonfeed is a self-hosted, single-user RSS post-processing service. Subscribe to upstream feeds, transform items with sandboxed Lua scripts, and publish the resulting RSS at `/feeds/<id>.xml`.

## Run with Docker

Export `APP_PASSWORD` and `SESSION_SECRET` before starting the container. Generate a session secret once with `openssl rand -hex 32` and reuse it across restarts.

```sh
docker run -d --name moonfeed -p 8080:8080 \
  -v moonfeed-data:/data \
  -e APP_PASSWORD -e SESSION_SECRET \
  -e APP_URL=http://localhost:8080 \
  ghcr.io/eternasuno/moon-feed:latest
```

Open <http://localhost:8080> and sign in with `APP_PASSWORD`.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_PASSWORD` | Required | Nonempty login password. |
| `APP_URL` | Required | Public HTTP or HTTPS origin, with an optional trailing slash. |
| `SESSION_SECRET` | Required | Session signing key. Exactly 64 hexadecimal characters encoding 32 bytes. |
| `PORT` | `8080` | HTTP listen port from 1 to 65535. |
| `DATA_DIR` | `/data` in Docker, `.data` otherwise | Directory for the SQLite database. |
| `ALLOW_PRIVATE_NETWORK` | `false` | Allow fetching feeds from private network addresses. |

## Development

On a fresh clone run `pnpm --dir web install --frozen-lockfile && pnpm --dir web build` (Go embeds `web/dist`), then `devenv up`. See [AGENTS.md](AGENTS.md) for development commands.

## License

[MIT](LICENSE)
