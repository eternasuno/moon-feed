# Moonfeed

Moonfeed is a self-hosted, single-user RSS post-processing service. Configure upstream RSS/Atom feeds and write Lua scripts that read the selected feeds, fetch pages, extract articles or call an LLM. Each script publishes its result as RSS at `/rss/<script-id>.xml`. Active scripts run on an interval in a resource-limited worker process. The editor documents every `ctx` function and can trial-run a draft without publishing, even while the script is paused.

## Run with Docker

Images are published to GitHub Container Registry for every release (`ghcr.io/eternasuno/moon-feed`, tagged with the version and `latest`; `linux/amd64` and `linux/arm64`).

Export `APP_PASSWORD` and `SESSION_SECRET` before starting the container. Generate a session secret once with `openssl rand -hex 32` and reuse it across restarts.

### Docker Compose

Save this as `docker-compose.yml` and run `docker compose up -d`:

```yaml
services:
  moonfeed:
    image: ghcr.io/eternasuno/moon-feed:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      APP_PASSWORD: ${APP_PASSWORD:?set APP_PASSWORD}
      SESSION_SECRET: ${SESSION_SECRET:?set SESSION_SECRET}
      APP_URL: http://localhost:8080
      GOMEMLIMIT: 256MiB
    mem_limit: 1280m
    volumes:
      - moonfeed-data:/data

volumes:
  moonfeed-data:
```

### docker run

```sh
docker run -d --name moonfeed -p 8080:8080 \
  -v moonfeed-data:/data \
  -e APP_PASSWORD -e SESSION_SECRET \
  -e APP_URL=http://localhost:8080 \
  -e GOMEMLIMIT=256MiB --memory 1280m \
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
| `ALLOW_PRIVATE_NETWORK` | `false` | Allow upstream feed fetches and `ctx.fetch` to reach private, loopback and link-local addresses. |
| `GOMEMLIMIT` | unset | Go runtime soft memory limit for the service process. See below. |

The settings page stores concurrency, global defaults, User-Agent, and Browserless and LLM configuration in the database. Each script can override its interval, run timeout, VM memory and total cache size. Each feed can override its maximum item count. Each scheduled run and trial uses a worker with the effective VM memory limit (`memory_mib`) and timeout (`timeout_sec`). The script’s `cache_mib` sets its total cache budget. Feed fetches and `ctx.fetch`, including Browserless, default to a 30-second timeout and have a 5 MiB limit per response body.

## Deployment

### Memory

Moonfeed idles at a few dozen MB. Set `GOMEMLIMIT` (for example `256MiB`) as a soft memory limit for the service process. Each worker sets its own Go soft limit to twice its VM memory limit plus 64 MiB. A watchdog stops it after two consecutive 10 ms samples strictly above twice its VM memory limit plus 128 MiB. A single large allocation can exceed the watchdog threshold between samples.

With the default two slots and 128 MiB VM limit, each worker has a 320 MiB soft limit and a 384 MiB watchdog threshold. The Docker example uses `--memory 1280m` to budget about 256 MiB for the service and up to 384 MiB per worker, with room for memory spikes and results. A scheduled result costs the service about one copy of the rendered XML on receipt. A trial also decodes the validated channel. In calibration, a trial with about 59 MiB of XML increased service memory by about 300 MiB. Lower concurrency or script memory limits if the container has less memory.

### Reverse proxy

Run Moonfeed behind a TLS-terminating reverse proxy and set `APP_URL` to the public origin, for example `https://feeds.example.com`. The origin matters:

- Output URLs shown in the UI and the `atom:link` in each feed are built from it.
- State-changing API requests must carry an `Origin` header equal to it, so the proxy must pass `Origin` through unchanged.
- Session cookies are marked `Secure` when it uses `https`.

Trial runs use the timeout selected for the draft (10 minutes by default). At the deadline the service stops the worker. The response still waits for any in-flight cache or LLM call in the service to finish. Set the proxy's upstream read timeout to accommodate the longest trial you expect to run. The examples below allow 11 minutes.

Caddy:

```caddyfile
feeds.example.com {
	reverse_proxy 127.0.0.1:8080 {
		transport http {
			read_timeout 11m
		}
	}
}
```

nginx:

```nginx
server {
    listen 443 ssl;
    server_name feeds.example.com;
    # ssl_certificate ...;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_read_timeout 660s;
    }
}
```

`GET /healthz` returns `ok` without authentication for health checks.

### Access control

The login page and static assets are public. Sign in with the admin password at `POST /api/login` to start a session. All other API routes require a session. Output feeds under `/rss/` are intentionally public so feed readers can fetch them; anyone who knows a script id can read its output. If outputs must stay private, serve Moonfeed only on a private network or VPN, or restrict `/rss/` at the proxy (for example with an IP allowlist or HTTP Basic auth that your feed reader supports).

### Data and permissions

All state lives in one SQLite database (with WAL files) in `DATA_DIR`. Moonfeed creates the directory with mode `0700` and the database files with mode `0600`, and runs with umask `077`. The container image runs as the unprivileged user `65532`; when bind-mounting a host directory instead of a named volume, create it owned by that user:

```sh
install -d -m 0700 -o 65532 -g 65532 /srv/moonfeed
docker run ... -v /srv/moonfeed:/data ...
```

The database stores the Browserless token and the LLM API key in plain text; the UI and logs only show masks. Protect the data directory and its backups accordingly.

Moonfeed locks the data directory, so a second process on the same directory refuses to start. To back up, stop the container and copy the directory, or use `sqlite3 moonfeed.db ".backup backup.db"` while it runs.

Native Windows support is for development only, without a single-instance lock or file-permission hardening.

### Failures and restarts

Expected conditions such as a missing record, a script deleted during its run, or a value too large for SQLite to store are handled as normal results (an oversized RSS output fails only that run and keeps the previous output; an oversized cache value is not stored). An unexpected database error in an HTTP request returns 500 for that request only. An unexpected database error in background scheduling or runs (disk, I/O, corruption, or a bug) is logged and Moonfeed exits with a non-zero status. Run it under a restart policy (`--restart unless-stopped`, a systemd `Restart=on-failure` unit, or your orchestrator's equivalent). On startup, runs interrupted by a crash or shutdown are recorded as failed with "interrupted by restart" and scheduled again if the script is active. On `SIGTERM` it stops starting runs and waits up to 10 seconds for HTTP requests and runs to stop; runs still in progress are recovered on the next start.

### Outbound requests

Upstream feed fetches and `ctx.fetch` refuse private, loopback, link-local and other non-public addresses, including after redirects and DNS changes. Set `ALLOW_PRIVATE_NETWORK=true` only when you trust every script and need to reach internal hosts. The Browserless endpoint and LLM base URL configured in settings are trusted and may be private; Moonfeed only checks the target URL it submits to Browserless, not the redirects or subresources the browser loads.

## Development

On a fresh clone run `pnpm --dir web install --frozen-lockfile && pnpm --dir web build` (Go embeds `web/dist`), then `devenv up`. See [AGENTS.md](AGENTS.md) for development commands.

## License

[MIT](LICENSE)
