# Moonfeed frontend UI/UX design

This document records the agreed interface design for the frontend rebuild. Functional requirements, API contracts, validation, and persistence remain in [SKILL.md](SKILL.md) and the Moonfeed specification.

## Visual system and shell

Use SolidJS, Tailwind CSS 4 and daisyUI 5. The themes keep the names `winter` (light) and `night` (dark) but are fully defined in `web/src/index.css`: day is night-ink indigo on moonlit paper, night is pale moonlight gold on a night sky. Use semantic theme colors only; the primary color marks interaction and the one main action. Status colors double as text and keep 4.5:1 on `base-100` and `base-200`. Prefer daisyUI components, then Tailwind's built-in utilities and scales. Shadows belong to popovers, dialogs and the sticky save bar.

Run status is a moon phase plus its label, never a filled badge: new-moon ring (never run), crescent (queued), half moon (running, pulsing unless reduced motion), full moon (succeeded), eclipsed ring (failed). Paused is a separate pause mark.

One 3.5rem sticky top bar serves every width: logo, Home, Feeds, API tokens, Settings (icon and label; icon only below `sm`, with accessible names), and a Preferences button. Script pages keep Home current. Preferences opens a popover holding the language and theme segmented radio groups and Log out. Sign-in shows the same radio groups at the top of the page.

Lists (Home scripts, Feeds, Tokens) are one bordered `base-100` surface with divided rows. From `@3xl` every row uses the same grid columns so values align, with each label above its value; narrower rows stack, keeping the icon actions at the top right beside the name. Icon actions are always visible and have accessible names and titles.

Toasts are neutral `base-100` surfaces with a `base-300` border and shadow; only the leading icon (check or alert) carries the status color.

## Home

The primary New script action sits only in the page header. New script and Duplicate create the script before opening it; while pending, the button shows a stacked spinner and keeps its width. The unboxed five-figure overview (label, value, detail) shows total scripts (active and paused), last-run failures (successes), running scripts, feeds and today's LLM tokens used / limit, separated by vertical rules when wide and in two columns when narrow.

Filters sit beside the Scripts heading: **All**, **Failed** and **Paused** with counts and a visible pressed state. Each row shows the name (its link covers the row, with an inset focus ring), status, lock, last run, last success, and Run now, Duplicate and Copy output URL; the last error takes a full-width line and wraps. Use the API's `output_url`. For an empty list, explain how Lua scripts turn feeds into RSS. For empty filtered results, name the filter and offer Show all scripts.

## Script workspace

The script page is a workbench that fills the viewport under the top bar (the `workbench` variant: at least 64rem wide and 34rem high). A title bar runs across the top; below it the Lua editor is always visible on the left and an inspector with tabs is on the right. Each pane scrolls internally and the page does not. Smaller or strongly zoomed viewports stack title bar, editor (60dvh) and inspector, and the page scrolls.

**Title bar**: back; the name as an inline input sized to its content; run status, paused mark and Unsaved changes mark; the output URL on one truncated line with lock and copy; then the **Scheduled runs** switch, **Trial run** and the primary **Save**. Controls wrap to their own row when narrow. New scripts start paused, so the switch must stay visible here. Form-level save errors appear directly below the bar.

**Editor pane**: a strip with the feed picker and Script documentation, then the editor, then the code error of a failed save. The picker button lists one or two feed names or a count for three or more. It opens an anchored non-modal popover with focus in a search input, one checkbox row per feed with its item limit, a no-match message and a Manage feeds link; Esc returns focus to the button.

**Inspector tabs**: **Preview** (default), **Settings**, **Run history** and **Cache**. Settings edits and the trial result survive switching; Run history and Cache reload when selected. Starting a trial selects Preview; a successful result never switches tabs by itself. Before the first trial, Preview explains what a trial does; while one runs it shows the status text and an aria-hidden skeleton. The result shows the status line, error, feed metadata, collapsed items and logs. The latest scheduled run follows: its error, then its logs. Long URLs, titles and content wrap or scroll locally.

**Settings tab**: run limits, output protection, then Delete script. Every inheritable number (the four limits and the feed item limit) uses one shared field: label on the left, a small **Use global default** switch at its top right, then the input and its description. While the switch is on, the input is disabled, shows the global value and saves `null`; switching it off restores the previous override or starts from the global value. The layout stays stable when toggling.

Run history and Cache use divided rows without a surrounding box, with their own empty, loading and retry states. The functional requirements define drafts, shortcuts, trial semantics and error handling.

## Feeds

Show Add feed as the primary action. When empty, suggest adding an RSS or Atom URL for scripts to read. Each feed row shows its name and URL, the scripts using it (short visible label “Used by”, list still named “Scripts using this feed”) or the no-users message, and the maximum item count with whether it follows the global default. Script names navigate to their scripts. Edit and Delete are clearly labelled actions; long names, URLs and lists wrap without clipping or forcing horizontal scrolling.

Add/edit uses a form dialog with URL, optional name, and a global-default versus custom item limit, using the same inheritable field as the script limits. Keep the item limit input visible in both modes. When inheriting, disable it, show the current global default, and save `null` for the item limit. In custom mode, enable the input and restore any override typed earlier in the dialog when switching back to custom. The delete confirmation names the feed, lists affected scripts and explains that their output changes only after their next successful run. Cancel is the default choice. Pending and error states stay within the active dialog as specified in the functional requirements.

Import OPML is a secondary button beside Add feed. Its form dialog holds a file input, then the preview as one divided list (checkbox, name, URL in muted monospace, and a status badge for Already exists, Duplicate in file, Imported or Failed with the error text below the row) with a select-all row above it; the list scrolls inside the dialog when long. The footer holds the progress or summary status, Close and Import. Long names and URLs wrap without widening the dialog.

## Global settings

Show all settings on one scrolling page, without tabs, as headed groups in this order: **Scheduling and defaults**, **Fetching**, **LLM**, **Decision** and **Output authentication** (RSS username and password). Each group has an `h2` heading and hint with its fields directly on the page, and a rule separates groups; a group whose secret is set ends with its delete-secret action. On wide screens (`lg`) a sticky "Sections" list to the left of the form links to each group, scrolling to it and focusing its heading without changing the address, and highlights (`aria-current`) the last group whose top has passed 40% of the viewport height (the last group once the page is scrolled to the end, and the clicked group immediately); narrower screens omit it. One save bar floats at the bottom of the viewport (sticky) with the saved/unsaved state, form-level errors and Save. Decision contains the endpoint URL, API key and model. Fetching combines User-Agent and Browserless endpoint/token in one group; there is no separate Browserless group. Scheduling contains workers and the run, item, memory and cache defaults. LLM contains base URL, API key, default model, timeout and daily token limit. All groups belong to one form, and Save submits all settings together. Display units, limits and field-specific errors. Empty endpoints disable their services. For secrets, show the masked set/not-set status, a blank input to retain the existing value, and a distinct clear option; never display the secret itself. On save, show progress and use returned settings to refresh the form.

When a global-settings save finds an invalid field, scroll it to the middle of the viewport (clear of the save bar) and focus it. When a script save finds an invalid field, reveal it where it lives (title bar, feed picker, or Settings tab) and focus it. For a Lua line error, mark the line and focus the editor. Keep form-level errors visible near Save.

## Tokens

The Tokens page lists names, masked hints, and creation, expiry and last-use times in aligned columns of the shared list surface, and indicates expired tokens. When empty, explain that tokens let external apps access the Moonfeed API and offer a secondary Create token action. Creation offers 1 hour, 1 day (default) and no expiry, with a warning for no expiry. The creation result shows the plaintext once with copy, the API base URL and a copyable curl example using `$MOONFEED_TOKEN`. Deletion requires confirmation of immediate revocation. API documentation and Script documentation share the Markdown dialog with raw Markdown copy. See the [Tokens functional requirements](SKILL.md#tokens-tokens) for request and state details.

## Sign-in and interaction states

Sign-in presents brand, password, submit, and language and theme controls. Errors stay near the form. Across pages, provide visible loading and retry states, pending feedback without shifting neighboring controls unnecessarily, success and copy feedback, and errors near their relevant action or field. Keep dialogs keyboard operable, focus-trapped when modal, and restore focus on close; block dismissal where the functional requirements require it. Clicking the backdrop (pointer pressed and released on the backdrop, so a drag that ends outside does not count) dismisses the documentation dialogs and every confirmation (same as Cancel; blocked while its operation is pending, like Esc); the feed add/edit and token creation dialogs ignore backdrop clicks so typed input and a newly shown token are never lost by accident, and still close with Esc or their buttons. Use visible focus and semantic controls, and make all actions available without hover. Support Chinese and English, long text, both themes, and zoom.

## Verification

When implementing, check the workbench and its stacked layout, narrow screens, both themes, English and Chinese, long feed names and script lists, and code/trial result growth. Check global/custom switches and preservation across tab changes; global settings must save together. Safari MCP tabs are hidden, so CodeMirror gutters and transitions can look stale; confirm in Chromium or with a substituted `requestAnimationFrame` before treating that as a defect. Verify loading, error, pending, success, focus and keyboard states in Safari using Safari MCP. At 390 CSS pixels in Safari, check long script names, filter and tab wrapping, trial feedback and keyboard focus without horizontal page overflow. Follow the functional requirements and project test commands for behavior and end-to-end coverage. In the protected output journey, valid Basic credentials reach the unpublished 404 and an admin session cookie alone gets 401. Static inspection is not proof of runtime behavior or accessibility.
