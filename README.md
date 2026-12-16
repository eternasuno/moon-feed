# Moonfeed

Moonfeed is a self-hosted, single-user RSS post-processing service. Configure upstream RSS/Atom feeds and write Lua scripts that read the selected feeds, fetch pages, extract articles or call an LLM. Each script publishes its result as RSS at `/rss/<script-id>.xml`. Active scripts run on an interval in a resource-limited worker process.

Above the editor, open **Script documentation** for details on every `ctx` function or choose **Trial run** to test your draft without publishing, even while the script is paused. Results appear in the output preview beside the editor on wide screens and below it on narrow ones, followed by the latest scheduled run's logs. You can expand items individually or all at once.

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
      - "127.0.0.1:8080:8080"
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
docker run -d --name moonfeed -p 127.0.0.1:8080:8080 \
  -v moonfeed-data:/data \
  -e APP_PASSWORD -e SESSION_SECRET \
  -e APP_URL=http://localhost:8080 \
  -e GOMEMLIMIT=256MiB --memory 1280m \
  ghcr.io/eternasuno/moon-feed:latest
```

Open <http://localhost:8080> and sign in with `APP_PASSWORD`. The examples publish the service on the host’s loopback address. Set `APP_URL` to the origin your browser, feed readers and API clients use.

**Upgrading.** Feeds have moved back to `PORT` (default `8080`) under `/rss/`. Repoint subscriptions that used port `8081` or the `RSS_URL` origin to the same `/rss/` paths on `APP_URL`. Each feed’s self link updates at its next successful run. Moonfeed no longer reads `ADMIN_HOST`, `RSS_PORT` or `RSS_URL`. The single listener now binds all interfaces.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `APP_PASSWORD` | Required | Nonempty login password. |
| `APP_URL` | Required | Public HTTP or HTTPS origin for the UI, APIs, output URLs and RSS self links, with an optional trailing slash. |
| `SESSION_SECRET` | Required | Session signing key. Exactly 64 hexadecimal characters encoding 32 bytes. |
| `PORT` | `8080` | Listen port on all interfaces, from 1 to 65535. |
| `DATA_DIR` | `/data` in Docker, `.data` otherwise | Directory for the SQLite database. |
| `ALLOW_PRIVATE_NETWORK` | `false` | Allow upstream feed fetches and `ctx.http.fetch` to reach private, loopback and link-local addresses. |
| `GOMEMLIMIT` | unset | Go runtime soft memory limit for the service process. See below. |

The settings page stores concurrency, global defaults, User-Agent, and Browserless and LLM configuration in the database. Each script can override its interval, run timeout, VM memory and total cache size. Each feed can override its maximum item count. Each scheduled run and trial uses a worker with the effective VM memory limit (`memory_mib`) and timeout (`timeout_sec`). The script’s `cache_mib` sets its total cache budget. Feed fetches and `ctx.http.fetch`, including Browserless, default to a 30-second timeout and have a 5 MiB limit per response body.

## Deployment

### Memory

Moonfeed idles at a few dozen MB. Set `GOMEMLIMIT` (for example `256MiB`) as a soft memory limit for the service process. Each worker sets its own Go soft limit to twice its VM memory limit plus 64 MiB. A watchdog stops it after two consecutive 10 ms samples strictly above twice its VM memory limit plus 128 MiB. A single large allocation can exceed the watchdog threshold between samples.

With the default two slots and 128 MiB VM limit, each worker has a 320 MiB soft limit and a 384 MiB watchdog threshold. The Docker example uses `--memory 1280m` to budget about 256 MiB for the service and up to 384 MiB per worker, with room for memory spikes and results. A scheduled result costs the service about one copy of the rendered XML on receipt. A trial also decodes the validated channel. In calibration, a trial with about 59 MiB of XML increased service memory by about 300 MiB. Lower concurrency or script memory limits if the container has less memory.

### Reverse proxy

Run Moonfeed behind a TLS-terminating reverse proxy. Set `APP_URL` to the public origin and forward that origin to port `8080`. If you require extra authentication at the proxy, you can exempt `/rss/` and `/external/` so feed readers and API clients can use Moonfeed’s own access controls. Forward the full path with its prefix and pass the `Authorization` and `Origin` headers through unchanged.

`APP_URL` sets the expected `Origin` for state-changing internal API requests and the origin for output URLs and feed self links. Session cookies are marked `Secure` when `APP_URL` uses HTTPS.

Trial runs use the timeout selected for the draft (10 minutes by default). At the deadline the service stops the worker. The response still waits for any in-flight cache or LLM call in the service to finish. Set the proxy's upstream read timeout to accommodate the longest trial you expect to run.

`GET /healthz` returns `ok` without authentication.

### Access control

The login page and static assets are public. Sign in with the admin password at `POST /api/login` to start a session. All other internal `/api/` routes require a session. Output feeds under `/rss/` are public by default. External API requests require a bearer token.

To protect a feed, set an RSS username and password under **Settings → Output authentication**, then enable **Output requires authentication** in the script settings and save. Protected feeds accept only HTTP Basic authentication, and both credentials must be set before anyone can read the feed. Use HTTPS and enter the credentials in your feed reader’s authentication fields. Keep using the same feed URL. Readers and caches may still hold copies fetched while the feed was public.

### Data and permissions

All state lives in one SQLite database (with WAL files) in `DATA_DIR`. Moonfeed creates the directory with mode `0700` and the database files with mode `0600`, and runs with umask `077`. The container image runs as the unprivileged user `65532`; when bind-mounting a host directory instead of a named volume, create it owned by that user:

```sh
install -d -m 0700 -o 65532 -g 65532 /srv/moonfeed
docker run ... -v /srv/moonfeed:/data ...
```

The database stores the Browserless token, the LLM API key and the RSS password in plain text; the UI and logs only show masks. Protect the data directory and its backups accordingly.

Moonfeed locks the data directory, so a second process on the same directory refuses to start. To back up, stop the container and copy the directory, or use `sqlite3 moonfeed.db ".backup backup.db"` while it runs.

Native Windows support is for development only, without a single-instance lock or file-permission hardening.

### Failures and restarts

Expected conditions such as a missing record, a script deleted during its run, or a value too large for SQLite to store are handled as normal results (an oversized RSS output fails only that run and keeps the previous output; an oversized cache value is not stored). An unexpected database error in an HTTP request returns 500 for that request only. An unexpected database error in background scheduling or runs (disk, I/O, corruption, or a bug) is logged and Moonfeed exits with a non-zero status. Run it under a restart policy (`--restart unless-stopped`, a systemd `Restart=on-failure` unit, or your orchestrator's equivalent). On startup, runs interrupted by a crash or shutdown are recorded as failed with "interrupted by restart" and scheduled again if the script is active. If the HTTP listener fails, Moonfeed exits. On `SIGTERM` it stops starting runs and allows up to 10 seconds for the HTTP server and running scripts to shut down. Runs still in progress are recovered on the next start.

### Outbound requests

Upstream feed fetches and `ctx.http.fetch` refuse private, loopback, link-local and other non-public addresses, including after redirects and DNS changes. Set `ALLOW_PRIVATE_NETWORK=true` only when you trust every script and need to reach internal hosts. The Browserless endpoint and LLM base URL configured in settings are trusted and may be private; Moonfeed only checks the target URL it submits to Browserless, not the redirects or subresources the browser loads.

## External API

Create a token on the **Tokens** page and copy it when it appears. Send `Authorization: Bearer <token>` to the base URL `APP_URL/external/api/v1`. Deleting the token revokes access immediately.

| Method and relative path | Operation |
| --- | --- |
| `GET /scripts` | List scripts |
| `GET /scripts/{id}` | Read a script |
| `POST /scripts` | Create a script |
| `PATCH /scripts/{id}` | Update a script, including pausing or resuming it |
| `POST /trial` | Trial-run a draft |
| `GET /feeds` | List feeds |
| `GET /script-docs` | Read the Lua script documentation |

The **API documentation** modal on the Tokens page provides a copyable agent skill with request formats and examples.

## Development

On a fresh clone run `pnpm --dir web install --frozen-lockfile`, then `devenv up` and open http://localhost:5173. Development builds skip embedding the frontend; building the binary, linting and tests need `pnpm --dir web build` first (Go embeds `web/dist`). See [AGENTS.md](AGENTS.md) for development commands.

## License

[MIT](LICENSE)
