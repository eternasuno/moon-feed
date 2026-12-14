---
name: moonfeed-frontend
description: Functional requirements of the Moonfeed admin frontend (pages, data each page loads, user actions, validation and error behavior, persistence, end-to-end journeys). Load before building, changing, testing or reviewing anything in web/. Contains no visual or layout decisions.
---

# Moonfeed frontend: functional requirements

This document lists what the admin frontend must do. For frontend layout, visual and interaction decisions, read [design.md](design.md). HTTP routes, payload shapes and validation ranges are defined in the `moonfeed-spec` design, section 13; business rules in `core.feature`. On conflict, the spec wins.

## Global

- **Languages.** Every user-visible text exists in Chinese and English. Initial language: the saved choice (`localStorage['moonfeed.locale']`), else the browser language (`zh*` → Chinese, otherwise English). Switching applies immediately, is saved, and sets the document language.
- **Theme preference.** System, light or dark; saved in `localStorage['moonfeed.theme']`; system follows the OS preference.
- **Session.** Every page except sign-in requires a session (`GET /api/session`). Without one the user is sent to sign-in. Any request answered with 401 (other than sign-in and the session check) sends the user to sign-in.
- **Requests.** Mutations send JSON (`Content-Type: application/json`, which the server's CSRF check requires). Requests started by a page are cancelled when the user leaves it; late answers never update a page the user has left.
- **Errors.** Server errors have the form `{error: {code, message, field?}}`. Users see a translated message per `code` (`validation`, `not_found`, `unauthorized`, `rate_limited`, `forbidden`, `conflict`, `internal`, `network` for connection failures); for `validation` the server message is appended (e.g. "请检查输入。 must be at least 15"); unknown codes show the server message. When `field` names an input of the form being submitted, the error is attached to that input (and announced to assistive technology); otherwise it is shown for the whole form. Editing the form clears the error.
- **Loading.** Each page indicates loading. If loading fails it shows the error and offers a retry. Exception: the Home list's automatic background refresh is silent (no loading indicator, no error notice; it keeps the last data).
- **Feedback.** Successful saves and deletions, and copy actions, produce a short confirmation; failures of background actions (e.g. logout) produce an error notice.
- **Times** are shown relative ("2 minutes ago", locale-aware, refreshing at least every 30 s) with the absolute date-time available; a missing time reads "Never".
- **Copy to clipboard** reports success or failure.
- **Unknown addresses** redirect to Home.
- **Output URLs.** Display and copy the API’s `output_url`, built from the configured `APP_URL` origin.
- **Accessibility.** Everything is operable by keyboard; every input, toggle and icon-only action has an accessible name; state such as "selected", "pressed", "current page", "invalid" and "busy" is exposed to assistive technology; dialogs trap focus, close with Esc unless an operation is in progress, and return focus.
- **Narrow screens.** All pages and navigation remain usable on a 390 px wide screen.
- Browser storage may be unavailable; the app keeps working without it.

## Navigation and account

- Sections: Home, Feeds, Settings, Tokens; the current section is indicated (Home is current for script pages).
- Change language and theme from any page, including sign-in.
- Log out (`POST /api/logout`) → sign-in page; on failure stay and show the error.

## Sign in (`/login`)

- Enter the admin password and submit (`POST /api/login`). While submitting, input is blocked. Success → Home. Failure → error shown (wrong password, rate limited, network).

## Home (`/`)

Data: `GET /api/stats`, `GET /api/scripts`.

- **Overview numbers**: total scripts, scripts whose last run succeeded, scripts whose last run failed, feeds, paused scripts, running now, and today's LLM tokens as "used / limit" (limit 0 → "unlimited"; token counts in K/M/B with K as the smallest unit and at most one decimal, e.g. 1.2K, 3.4M; other numbers locale-formatted).
- **Script filters.** Select one of All (default), Failed (last run failed) or Paused. Expose the pressed state and count each filter from the full script list. A script can match both Failed and Paused. When Failed or Paused has no matches, identify the empty filter and offer to show all scripts.
- **Script list** (server order), per script: name (opens the script), run status (running while `state=running`; otherwise succeeded/failed from `last_run`; otherwise "never run"), paused status when `status=paused`, a lock badge when `auth_required` is true, last run time (`started_at` while running, else `last_run.started_at`), last success time, last error if any, an action to copy its output URL (`output_url`), an action to duplicate it (opens `/scripts/new?from={id}`), and a run-now action.
  - Run status on Home only: "queued" for an active idle script whose `next_run_at` has passed (precedence: running > queued > last run result). "Now" is the later of the shared 30 s clock and the time the list last loaded.
  - **Run now** (`POST /api/scripts/{id}/run`, no body): disabled with an explanation while paused, running or queued (same "queued" rule as the status); while its request is pending it is busy and sends no second request, even if the row is filtered out and back. Success → confirmation that the script is queued and the scheduler checks about every 5 minutes when a slot is free (no promised maximum wait). Failure → error notice (`conflict`: the script's state changed). Either way the list refreshes.
- **Automatic refresh** of stats and the list (silent, see Loading): at most one refresh in flight; refresh requests arriving meanwhile coalesce into one follow-up refresh. After both requests settle, schedule from the unfiltered list: any failure → retry in 30 s; any running or queued script → 30 s; else a wake-up at the earliest future `next_run_at` of an active script (capped at 1 h; a wake-up before the due time only re-arms, without a request); else nothing. While the page is hidden, the refresh timer is cleared and no new refresh starts (requests already in flight finish without scheduling another); becoming visible refreshes once. Leaving the page stops everything. Each successful list or stats result applies independently; surviving rows keep their DOM, focus and filter.
- No scripts → an empty-state message. Action: create a new script (`/scripts/new`).

## Feeds (`/feeds`)

Data: `GET /api/feeds`, and the global `default_max_items` from `GET /api/settings`.

- **List**, per feed: name, URL, maximum items ("N items", or "N items (global)" when following the global default), the scripts using it (each opens the script) or "No scripts use this feed", and Edit / Delete actions named after the feed.
- No feeds → empty-state message. Action: add a feed.
- **Add / edit**: URL (required, URL format), name (optional; blank → omitted so the server uses the upstream title), maximum items either following the global default (a "Use global default" switch, on by default for new feeds) → `max_items: null`, or an override 1–500 (required) prefilled with the global value when the user switches to override. Save → `POST /api/feeds` / `PATCH /api/feeds/{id}`. While saving, input and cancel are blocked. Success → closes, confirmation "Feed saved.", list refreshed. Failure → stays open with the error (the server fetches the URL once, e.g. `upstream returned HTTP 503` on the URL field).
- **Delete** requires confirmation that names the feed, lists the scripts using it and states "Their outputs change only after their next successful run." Cancel is the default choice. Success → confirmation "Feed deleted.", list refreshed; failure → error shown in the confirmation; while deleting, both choices are blocked.

## Settings (`/settings`)

Data: `GET /api/settings`; saved together with `PUT /api/settings`.

- **Scheduling and defaults**: concurrent workers (1–8), default run interval (15–525600 min), default maximum items (1–500), default run timeout (30–3600 s), default memory limit (16–1024 MiB), default cache limit (1–1024 MiB).
- **Fetching**: user agent (required).
- **Browserless**: endpoint URL (optional, empty disables), token (secret).
- **LLM**: base URL (optional, empty disables), API key (secret), default model, request timeout (5–600 s), daily token limit entered in K tokens (≥ 0, at most one decimal, 0 = unlimited). When the base URL is set, the default model and an API key (a saved one counts unless it is being deleted) are required.
- **Decision** (`ctx.llm.decide`, System One API): endpoint URL (optional, full endpoint, placeholder `https://api.typesafe.ai/v1/systemone`), API key (secret), model (placeholder `jev-latest`); no defaults. When the endpoint URL is set, the model and an API key (a saved one counts unless it is being deleted) are required. Timeout and daily token limit follow the LLM settings.
- **Output authentication**. RSS username (`rss_auth_username`, optional, no colon or ASCII control characters) and RSS password (`rss_auth_password`, secret, empty or at least 16 Unicode code points, no ASCII control characters). Protected outputs accept only HTTP Basic with both credentials.
- Values are prefilled; numbers show their unit and enforce their ranges before submit.
- **Secrets** are never displayed: the input starts empty and its description says "Not set." or "Set (••••3456); leave empty to keep it."; when a secret is set the user can choose to clear it. Payload: clear chosen → `""`; blank → `null` (unchanged); otherwise the typed value. Endpoint, base URL and model are trimmed.
- Save: input blocked while saving; success → confirmation "Settings saved." and the form shows the values returned by the server (secret inputs empty again); failure → field or form error.

## Tokens (`/tokens`)

Data comes from `GET /api/tokens` in server order, newest first.

- **List.** Show the name, masked hint (`••••` plus the last four characters), creation time, expiry (Never for null and an expired indicator when expired), and last-use time (Never used for null). Offer a create action in the empty state.
- **Create.** Require a name. Offer 1 hour, 1 day (default), or no expiry. When no expiry is selected, warn that the token stays valid until deleted. Send `POST /api/tokens` with the name and `expires_at` as the selected future time in UTC milliseconds or `null`.
- **Capture.** Show the plaintext only in the creation result, with a copy action and a warning that it cannot be shown again. Discard it on dismissal and keep it out of browser storage. Show the API base URL (`location.origin` + `/external/api/v1`) and a copyable curl example for `/scripts` using `$MOONFEED_TOKEN`.
- **Delete.** Confirm with the token name and state that clients using it lose access immediately. On success refresh the list. Show failures in the active dialog.
- **API documentation.** Open a modal which fetches `GET /api/api-docs` on demand, renders the Markdown and copies the raw Markdown on request. Use the same dialog as Script documentation with the matching title, loader and copy label.

## Script (`/scripts/new`, `/scripts/{id}`)

Data: the script (`GET /api/scripts/{id}`, existing only), feeds (`GET /api/feeds`) and global defaults (`GET /api/settings`). The four areas below — code, settings, trial, history — belong to one editing session: unsaved edits in any area survive moving between areas.

- **Duplicate** (`/scripts/new?from={id}`): additionally loads the source script (`GET /api/scripts/{id}`; failure → page load error with retry) and starts a new script whose code, feeds, four overrides and output protection equal the source's, with the name empty. Nothing is created until the user saves (create, as for any new script). The copied code replaces any stored `new` draft and counts as an unsaved draft.
- **Summary**: name (or "New script"), run status (never "queued"), paused status and lock badge (as on Home), output URL with copy (existing only), last error from `last_run.error` labelled as the last error.
- **Pause / resume** (existing only): `PATCH {status: "paused" | "active"}`; blocked while saving; updates the status without discarding unsaved edits; failure → error.
- **Settings**: name (required, trimmed); feeds to read (multi-select of all feeds, saved as `feed_ids`; no feeds → message); run interval (15–525600 min), run timeout (30–3600 s), memory limit (16–1024 MiB), cache limit (1–1024 MiB), each either following its global default (a "Use global default" switch named after the field, whose description gives the current global value) → `null`, or a required override prefilled with the global value when switched; a typed override survives switching back and forth.
- **Output protection**. The settings toggle starts off for new scripts and uses the saved value for existing scripts. When on and either RSS credential is unset, show a warning linking to `/settings` that says nobody can read the feed until both are set.
- **Code**: Lua editor (CodeMirror 6) with syntax highlighting, line numbers, soft wrap and localized editor texts; accessible name "Lua script"; fixed height, long scripts scroll inside it.
  - Drafts: edits are kept in `localStorage['moonfeed.draft.{id|new}']` (debounced ~350 ms, flushed when leaving the page), restored on open, removed when equal to the saved code. While the code differs from the saved code an "Unsaved draft" notice is visible.
  - Ctrl/⌘+S saves from anywhere on the page.
- **Save**: create (`POST /api/scripts`) or update (`PATCH`) with name, code, `feed_ids`, the four overrides and `auth_required` (`true` or `false`). While saving, input is blocked and the save action shows progress. Success → confirmation "Script saved.", draft notice cleared, edits typed during the request remain as a draft; after creating → the address becomes `/scripts/{newId}` (replacing history) and any remaining draft moves to the new id. Failure → field error on its input, otherwise a form error; a message starting with `script:<line>:` marks that line in the editor and brings it into view, only if the editor still contains the submitted code; the mark disappears on the next edit.
- **Trial run** (new, paused or saved): `POST /api/trial` with `script_id` (saved only), the current editor code, the current feed selection, and the timeout and memory overrides (omitted when following the default). While running: a "Running trial…" indication and no second trial. A new trial replaces the previous result. Result: a status line (succeeded/failed, item count when a feed was produced, elapsed time); error (marks the line as for save); feed metadata (title or "(Untitled)", link only for `http`/`https` URLs, description as text, latest item time); items, each collapsed to its title and relative publication time, expanding individually or all at once ("Expand all" / "Collapse all" when there are several) to show the absolute time, link (a link only for `http`/`https` URLs), GUID and description (server-sanitized HTML, rendered; "No content" when empty); "No items" when empty; trial logs or "No logs". Every log display (trial, latest scheduled run, run history) offers a copy action for the whole log while it has entries. The raw XML is not shown; the published output is read at the output URL. Request failure → error.
  - **Trial feedback.** When Code is visible, bring the completed result or request error into view. Give a matching code error priority and reveal its line when valid. If the draft changed, show the result without marking a stale line. When revealing a keyboard-triggered result, focus its heading only if focus remains on Trial run or the document body and no modal is open.
- **Latest scheduled-run logs** (existing only): `last_logs` or "No logs".
- **Run history** (existing only): `GET /api/scripts/{id}/runs`, newest first; per run: status, start time, duration ("took 2.5 s"), item count for successful runs, error; the user can open a run to load and read its logs (`GET …/runs/{run_id}`). No runs → "No scheduled runs yet.".
- **Cache** (existing only, loaded when its tab opens): `GET /api/scripts/{id}/cache`. Shows "used / limit · N entries" (limit = the script's `cache_mib` override, else `default_cache_mib`) and a refresh action. A key-prefix search (debounced, ~350 ms) reloads from the first page and clears the selection. Rows in key order: checkbox named after the key, key (full key on hover), size, write time; "Load more" while `next_after` is set (selection kept). Expanding a row loads `GET …/cache/{entry_id}` and shows `value` as read-only text with copy; when `truncated`, a notice gives the total size. Select all covers loaded rows (indeterminate when partial). With a selection: "{n} selected" and "Delete selected" → confirmation ("Delete {n} cache entries?", next run recomputes them; cancel default; blocked while deleting; errors in the dialog) → `POST …/cache/delete {entry_ids}`; success → "Deleted {n} cache entries." from `deleted`, selection cleared, summary and first page reloaded. No clear-all action. Empty: "No cache entries yet. Trial runs do not write the cache."; no prefix match: "No matching cache entries.". Cache controls never submit or alter the script form.
- **Script documentation**: on request, fetch `GET /api/script-docs` (Markdown), show it rendered, allow copying the Markdown, and dismiss.
- **Delete** (existing only) with confirmation ("Delete “{name}”?", stating the script and its RSS output are deleted). Success → draft removed, confirmation "Script deleted.", go to Home.

## Testing

- **Fast tests** (Vitest, `web/test`): cover the behavior above with the API request modules mocked — loading/error/retry, field and form errors, blocked input while pending, request payloads, navigation, drafts, line marking, trial feedback for matching and changed drafts, filter counts and empty-result reset, run now and queued status, automatic Home refresh (fake timers and a mocked `document.visibilityState`), secrets, output protection toggle, warning and badges, token list and lifecycle, both documentation modals, and the cache tab (search, load more, selection, value view, delete confirmation).
- **End-to-end** (Playwright, `web/e2e`, Chinese locale, the real binary with a temporary database and `e2e/fixtures/server.ts`; harness: `playwright.config.ts`, `e2e/env.ts`, `e2e/auth.setup.ts`):
  - sign in;
  - add a feed with a maximum-items override; an unreachable feed URL shows the error and nothing is saved; delete a feed used by scripts;
  - create a script with two feeds and trial-run the draft;
  - pause and resume persist across reload;
  - run now: a paused script's disabled button does not open the script when clicked; a new active script shows as queued with run now disabled;
  - an invalid return value fails the trial;
  - a trial over its deadline fails and the next trial succeeds; same for the memory limit;
  - a syntax error on save keeps the user on `/scripts/new` with the line error;
  - output before any success / a failing saved trial; copy the output URL;
  - configure RSS credentials and protect an unpublished script. Verify that valid Basic credentials reach the unpublished 404, that anonymous requests and requests with only an admin session cookie get 401, and that password rotation rejects the old password;
  - fetch and extract a page, and select links from a page, in a trial;
  - configure the LLM and trial-run a script that calls it; Home shows today's tokens;
  - open the API skill, create a token, use the external API without cookies, then delete the token and verify revocation;
  - exercise the SPA, health check, RSS and API on one origin and check reserved paths.
