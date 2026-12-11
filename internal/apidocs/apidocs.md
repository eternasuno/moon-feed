---
name: moonfeed
description: Create, read, update and trial-run Moonfeed scripts (Lua RSS post-processing) through the Moonfeed external API with curl. Use when the user asks to write, fix, test or change a Moonfeed script or to look up Moonfeed feeds or scripts.
---

# Moonfeed external API

Moonfeed runs Lua scripts that read RSS/Atom feeds and publish one RSS feed per script. This skill covers the HTTP API only. The script language, the `ctx` functions and the required return value are documented by the server itself: always read them from `GET /script-docs` before writing or changing code, and never guess them.

## Setup

The user provides two environment variables:

- `MOONFEED_URL`: the Moonfeed origin, for example `https://moonfeed.example.com` (no trailing path).
- `MOONFEED_TOKEN`: an API token created on the Moonfeed Tokens page.

Never print, echo, paste or store the token; always reference `$MOONFEED_TOKEN`. If either variable is missing, ask the user to set it.

All routes are under `$MOONFEED_URL/external/api/v1`:

```sh
api() { curl -sS -H "Authorization: Bearer $MOONFEED_TOKEN" "$@"; }
API="$MOONFEED_URL/external/api/v1"

api "$API/scripts"                                       # GET
api -X PATCH "$API/scripts/$ID" \
  -H 'Content-Type: application/json' --data @body.json  # JSON body
```

Requests with a body must send exactly one `Content-Type: application/json` header. Build bodies with `jq` or a file instead of hand-escaping Lua code inside shell strings. Timestamps are UTC Unix milliseconds. IDs are opaque strings.

## Routes

| Method and path | Purpose |
| --- | --- |
| `GET /script-docs` | Script documentation (Markdown): script shape, `ctx` functions, input, return value, sandbox limits, an example |
| `GET /feeds` | Configured feeds |
| `GET /scripts` | Script summaries |
| `GET /scripts/{id}` | One script with its code and latest scheduled run logs |
| `POST /trial` | Run code once without saving or publishing anything |
| `POST /scripts` | Create a script |
| `PATCH /scripts/{id}` | Change a script |

Feeds, deleting scripts, run history and settings are managed by the user in the Moonfeed UI.

### Feeds

`GET /feeds` returns an array of `{id, name, url, max_items, created_at, used_by}`. `max_items` is the number of newest items a script receives from the feed (`null` follows the global default). `used_by` is an array of `{id, name}` scripts selecting the feed. If a needed feed is missing, ask the user to add it in the UI.

### Scripts

A summary contains:

- `id`, `name`, `status` (`active` or `paused`), `auth_required` (output needs HTTP Basic), `feed_ids`, `output_url` (the published RSS URL)
- overrides `interval_min`, `timeout_sec`, `memory_mib`, `cache_mib` (`null` follows the global default)
- job `state` (`idle` or `running`), `started_at`, `next_run_at`, `last_success_at`
- `last_run`: `null` before the first scheduled run, otherwise `{id, started_at, finished_at, status, error, item_count}` with `status` `succeeded` or `failed`

`GET /scripts/{id}` adds `code` and `last_logs` (log lines of the latest scheduled run, empty before the first run).

`POST /scripts` body:

```json
{
  "name": "Example digest",
  "code": "return { title = ..., link = ..., description = ..., items = {...} }",
  "feed_ids": ["<feed id>"],
  "status": "paused",
  "interval_min": 60
}
```

`name`, `code` and `feed_ids` are required. Optional: `status` (default `active`), `auth_required` (default `false`), `interval_min` (15–525600), `timeout_sec` (30–3600), `memory_mib` (16–1024), `cache_mib` (1–1024). Responds 201 with the script detail. An active script is scheduled to run right away.

`PATCH /scripts/{id}` accepts the same fields, all optional. An omitted field keeps its value. For the four overrides, `null` switches back to the global default. Pause or resume with `{"status": "paused"}` or `{"status": "active"}`. Responds with the script detail.

Saving compiles the code first. A syntax error rejects the save with 422 `{"error": {"code": "validation", "field": "code", "message": "..."}}`; the message includes the line number.

### Trial runs

`POST /trial` body: `{"code": "...", "feed_ids": [...], "script_id": "...", "timeout_sec": 60, "memory_mib": 128}`. `code` and `feed_ids` are required. `script_id` lets the run read that script's cache. Omitted limits use the global defaults.

A trial runs the code once over a live fetch of the feeds, with the same validation as a scheduled run. It never saves the code and never writes the output, the cache or the run history. It does consume LLM tokens when the code calls `ctx.llm`, and it can take as long as the timeout; wait for the response.

The response is 200 for both outcomes:

- success: `{"ok": true, "error": "", "logs": [...], "feed": {"title", "link", "description", "items": [{"guid", "title", "link", "description", "pub_date"}]}, "xml": "...", "elapsed_ms": 1234}`
- script failure: `{"ok": false, "error": "...", "logs": [...], "feed": null, ...}`; `error` explains the failure (runtime error with line, invalid return value with its field path, limit exceeded, feed fetch failure).

A malformed request body or an invalid field (for example an out-of-range `timeout_sec` or an unknown feed ID) returns 400 with `code` `validation`; `field` names the field when it applies.

## Errors

Errors use `{"error": {"code": "...", "message": "...", "field": "..."}}` (`field` only when it applies). Branch on `code` and status, not on `message`.

| Status | `code` | Meaning and action |
| --- | --- | --- |
| 401 | `unauthorized` | Token missing, unknown, deleted or expired. Ask the user for a new token; do not retry |
| 400 | `validation` | Invalid trial request (`POST /trial` only). Fix the body |
| 403 | `forbidden` | Missing or wrong `Content-Type` on a request with a body. Fix the header |
| 404 | `not_found` | Unknown script or route. Re-list scripts |
| 422 | `validation` | A field is invalid; `field` names it. With `field` `code` it is a syntax error and the message has the line. Fix the value or the code |
| 500 | `internal` | Server error. Report it to the user; do not loop |

## Workflow

1. `GET /script-docs` once per task and follow it for everything about the code.
2. `GET /feeds` and `GET /scripts` to find feed IDs and the script to change. For an existing script, `GET /scripts/{id}` to read its current `code` and `last_logs`.
3. Write or edit the code, then `POST /trial` with the intended `feed_ids` (and `script_id` for an existing script). Repeat until `ok` is `true`, the items look right and the logs show no unexpected problems.
4. Save: `PATCH /scripts/{id}` with the new `code` (and other changed fields only), or `POST /scripts` for a new script. Create new scripts with `"status": "paused"` unless the user asked for them to start running.
5. Report to the user: what changed, the trial result (item count, notable logs) and the script's `output_url`. Scheduled results appear in `last_run` after the next run.

## Safety

- Confirm with the user before overwriting the code of an existing script, pausing or resuming it, changing `feed_ids`, or turning `auth_required` on or off. Show the intended change first.
- Always trial-run before saving changed code.
- Keep trial runs purposeful; each one fetches the feeds live and may spend LLM tokens.
- Do not include the token, Basic credentials or other secrets in code, logs, commits or messages.
