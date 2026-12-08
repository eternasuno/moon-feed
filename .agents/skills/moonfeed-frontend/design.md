# Moonfeed frontend UI/UX design

This document records the agreed interface design for the frontend rebuild. Functional requirements, API contracts, validation, and persistence remain in [SKILL.md](SKILL.md) and the Moonfeed specification.

## Visual system and shell

Use SolidJS, Tailwind CSS 4 and daisyUI 5. Use daisyUI's built-in `light` and `dark` themes, without custom color palettes or theme color overrides. Use semantic theme colors and their matching content colors; use color alongside text or icons for state. Prefer daisyUI components and variants, then Tailwind's built-in utilities and scales. Wireframe gray is illustrative only. Keep the layout calm and legible, with clear typography, restrained borders and spacing. Use cards for the overview and readable list surfaces for records; avoid decorative clutter.

On desktop, use a left navigation sidebar and a main content area. Navigation contains Home, Feeds and Settings; script pages keep Home selected. The sidebar can collapse even on wide screens: an accessible collapse control in the expanded sidebar switches to a narrow icon rail. In the collapsed rail, the logo acts as the expand button and has an accessible name that describes the action. The icon rail retains all navigation and preference actions, accessible names and current-page indication; show a label on hover or keyboard focus. Expanding restores the full labels. Main content uses the freed space. On narrow screens, provide a top bar and an accessible modal navigation menu; all pages remain usable at 390 CSS pixels, with natural wrapping rather than horizontal page overflow.

At the bottom of the expanded sidebar, provide separate language and theme controls showing their current selections, plus sign out. Language opens a menu with 简体中文 and English; theme opens a menu with System, Light and Dark. Mark the selected option, apply changes immediately and persist according to the functional requirements. System follows the operating system. When collapsed, language and theme have separate icon buttons that open the same menus. Menus are keyboard operable, dismissible and return focus to their trigger. Language and theme remain available on sign-in.

## Home

Show the page title and a primary New script action. Present the overview as daisyUI statistics cards or a cohesive stats group: total scripts, last-run successes, last-run failures, currently running, feeds, paused scripts, and today's LLM tokens used / limit. Show an unlimited limit as specified in the functional requirements. These categories may overlap; do not imply the counts sum to the total. Provide an explicit failed-only filter in or adjacent to the failure statistic, with selected state and a clear way to remove the filter.

Below the overview, show scripts in server order as legible list rows or lightweight cards. Name links to the script; show running/succeeded/failed/never-run status, paused status independently, last run and last success times, last error where present, and a copy-output-link action. Distinguish statuses with labels as well as color. Empty scripts and an empty failed filter have distinct messages; provide New script in the empty state.

## Script workspace

The header contains back navigation, name, run and paused status, last error when present, output-link copy, pause/resume, and Save as applicable. Keep destructive deletion in a distinct danger area of Settings, with the required confirmation. New scripts omit actions and history that require an existing script.

The tabs are **Code**, **Settings**, and **History**. Trial is part of Code, not a separate tab. The three tabs share one editing session: switching must preserve unsaved code, settings and selected feeds. The Code tab uses the full content width: a fixed-height editor first (long scripts scroll inside it), then documentation and trial actions directly below it, then trial status and results, so a finished trial is visible without scrolling logic. Do not use a side-by-side editor/results layout. Results can grow vertically without squeezing the editor; show elapsed time, errors, output items and logs as defined in the functional requirements. A trial uses the current draft and selections. Indicate running and prevent a second trial while pending. Syntax errors identify the relevant line in the editor. Script documentation opens on request as a dismissible modal reading panel with copy action.

Settings contains name, feed selection and run limits. For each of interval, timeout, memory and cache, provide an independently labelled **Use global default** switch and a visible input with units and allowed range. Every inheritable number (these four and the feed item limit) uses one shared field: label on the left, a small switch at its top right, then the input and its description; lay the four limits out in a two-column grid on wide screens. When the switch is on, disable the input, display the current global value in it, and save the override as `null`. When the switch is off, enable the input and restore the previous override if one exists, including a value entered earlier in the editing session. If there is no previous override, initialize the input with the current global value. Keep the layout stable when toggling the switch. Show field errors at the field.

Show the latest scheduled-run logs under the editor, with a no-logs state. History displays scheduled runs newest first with status, time, duration and item count or error. Opening an entry loads its logs; include appropriate empty, loading and retry states. The functional requirements define draft persistence, save shortcuts, trial semantics and all error handling.

## Feeds

Show Add feed as the primary action. Each feed has a readable list surface containing its name, URL, maximum item count and whether it follows the global default, followed on a **separate line** by the scripts using it or the no-users message. Script names navigate to their scripts. Edit and Delete are clearly labelled actions; long names, URLs and lists wrap without clipping or forcing horizontal scrolling.

Add/edit uses a form dialog with URL, optional name, and a global-default versus custom item limit, using the same inheritable field as the script limits. Keep the item limit input visible in both modes. When inheriting, disable it, show the current global default, and save `null` for the item limit. In custom mode, enable the input and restore any override typed earlier in the dialog when switching back to custom. The delete confirmation names the feed, lists affected scripts and explains that their output changes only after their next successful run. Cancel is the default choice. Pending and error states stay within the active dialog as specified in the functional requirements.

## Global settings

Use three tabs: **Scheduling and defaults**, **Fetching**, and **LLM**. Match the script workspace tabs in styling, spacing and active-state treatment by using the same horizontal tab list component. Fetching combines User-Agent and Browserless endpoint/token in one tab; there is no separate Browserless tab. Scheduling contains workers and the run, item, memory and cache defaults. LLM contains base URL, API key, default model, timeout and daily token limit. All tabs belong to the same form: switching tabs preserves edits, and Save submits all settings together, including changes on other tabs. Display units, limits and field-specific errors. Empty endpoints disable their services. For secrets, show the masked set/not-set status, a blank input to retain the existing value, and a distinct clear option; never display the secret itself. On save, show progress and use returned settings to refresh the form.

When a script or global-settings save finds an invalid field on another tab, select that tab and focus the first invalid field. For a Lua line error, select Code, mark the line and focus the editor. Keep form-level errors visible near Save.

## Sign-in and interaction states

Sign-in presents brand, password, submit, and language and theme controls. Errors stay near the form. Across pages, provide visible loading and retry states, pending feedback without shifting neighboring controls unnecessarily, success and copy feedback, and errors near their relevant action or field. Keep dialogs keyboard operable, focus-trapped when modal, and restore focus on close; block dismissal where the functional requirements require it. Use visible focus and semantic controls, and make all actions available without hover. Support Chinese and English, long text, both built-in themes, and zoom.

## Verification

When implementing, check representative desktop expanded/collapsed navigation, narrow screens, both themes, English and Chinese, long feed names and script lists, and code/trial result growth. Check global/custom switches and preservation across tab changes; global settings must retain changes between tabs and save together. Verify loading, error, pending, success, focus and keyboard states in Safari using Safari MCP. Follow the functional requirements and project test commands for behavior and end-to-end coverage. Static inspection is not proof of runtime behavior or accessibility.
