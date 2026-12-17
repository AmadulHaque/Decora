# Web server calm redesign verification — 2026-12-17

Branch: `feature/web-server-calm-redesign` (cut from updated `main` at `3063c1a`).
Scope: Web Server page only (nginx / Apache / Caddy / OpenLiteSpeed / lighttpd). PM2 remains
its own separate page. Design, layout, colour and copy-around-tabs only; no behaviour change.

## Design-language audit

Read before changing code: `frontend/src/styles/tokens.css`, the shared controls in
`frontend/src/styles/app.css` (`.btn`, `.status-dot`, `.ws-count`, `.ws-config*`, `.modal*`,
`.empty-state`), and the app's best pages — Home, Servers Overview, Docker, Deploy stages and
Notes.

Match points applied:

- Decora canvas and cards: `--bg`, `--surface`, `--surface-2`, `--surface-3`, `--border`,
  `--shadow-card`; 1px hairlines, 10px card radius, no saturated fills on large surfaces.
- One accent: `--accent` blue for primary actions and the hero identity mark (the same
  `.srv-hero` / `.srv-hero-mark` treatment used by Servers Overview). No other accent hue.
- Status language: neutral pill chips with a 6px `.status-dot` (income = running/enabled/
  available, `off` = stopped/disabled, warning/error = missing prerequisite), matching Home and
  Docker rows. Soft semantic washes are reserved for real alerts and dialogs.
- Tabs: replaced the page-specific bordered pill tab bar with the Docker page's underline tab
  language (`.docker-tabs` / `.docker-tab` geometry and neutral active state).
- Layout: kept the summary hero + tab strip + tabs; kept the Home/Docker heading row pattern
  (title left, refresh/add/install actions right, same row, compact `btn … small` buttons).
- Shared CSS left untouched: `.ws-chip.ok/.accent/off`, `.ws-logo`, `.ws-count`, `.ws-section-head`,
  `.ws-kind-option.active`, `.ws-config-item.active` are shared with Databases, PM2, Runtimes,
  Cron and Quick actions. The Web Server page now uses its own neutral `.wsp-chip` instead of
  the coloured `.ws-chip` modifiers.
- No new tokens, no new dependencies, no theme/token file edits, no PM2 changes.

## Colour audit — every page colour removed or kept

### Removed / muted (page-specific rainbow colours)

| Selector / usage | Before | After | Reason |
|---|---|---|---|
| `.ws-site-icon` | accent-mix border, `--accent-soft` bg, `--accent-text` icon | `--border`, `--surface-2`, `--text-muted` | Kind is already shown by icon + chip; removes a decorative accent tile |
| `.ws-site-icon.php` | `--warning-soft` bg / `--warning` icon | deleted | PHP is not a warning; removes the yellow tile |
| `.ws-site-icon.proxy` | `--income-soft` bg / `--income` icon | deleted | Proxy is not a success state; removes the green tile |
| `.ws-kind-chip.static` | `--accent-soft` bg / `--accent-text` | deleted | Removes a fourth rainbow chip from each site row |
| `.ws-kind-chip.php` | `--warning-soft` bg / `--warning` | deleted | Same; neutral chip remains |
| `.ws-kind-chip.proxy` | `--income-soft` bg / `--income` | deleted | Same; neutral chip remains |
| `.ws-port-proto` | `--accent-soft` bg / `--accent-text` | `--surface-3` / `--text-muted` | Protocol is metadata, not a primary accent |
| `.wsp-tab.active` | accent-mix border, `--accent-soft` bg, `--accent-text` | `--surface-3` / `--text` | Matches Docker tab active state; removes the blue tab block |
| `.wsp-tab.active .ws-count` | accent-mix bg / `--accent-text` | `--surface` / `--text-muted` | Neutral count inside active tab |
| `.wsp-prereq-chip.ok` | `--income` border mix, `--income-soft` bg, `--income` text | deleted; neutral chip + income dot | Four green filled pills reduced to quiet chips with small semantic dots |
| `.wsp-prereq-chip.warning` | `--warning` border mix, `--warning-soft` bg, `--warning` text | deleted; neutral chip + warning dot | Status stays readable without a yellow wash |
| `.wsp-prereq-chip.missing` | `--expense` border mix, `--expense-soft` bg, `--expense` text | deleted; neutral chip + error dot | Alert banner below carries the strong warning |
| `.wsp-section-ico.ok` | `--income` border/soft/text green tile | deleted; neutral tile | Section identity does not need a green tile |
| `.wsp-section-ico.accent` | accent border/soft/text blue tile | deleted; neutral tile | Removes a second accent tile next to the green one |
| `.wsp-server-card.is-running` | `--income` border + 3px inset `--income` stripe | deleted; neutral card | Large green stripe was the loudest element; Running chip dot carries state |
| `.wsp-server-card.is-stopped` | `--warning` border + 3px inset `--warning` stripe | deleted; neutral card | Same; Stopped uses the off dot |
| `.wsp-server-logo` | accent-mix border, `--accent-soft`, `--accent-text` | `--border`, `--surface-2`, `--text-muted` | Neutral row avatar like Home/Overview; hero keeps the one accent |
| `.wsp-available-card.is-blocked` | `--warning` border + `--warning-soft` 22% wash | deleted; neutral card | Blocking is clear from the chip, package line and disabled Install |
| `.wsp-available-card.is-blocked .wsp-available-icon` | `--warning` border/soft/text | deleted; neutral tile | Removes another yellow tile |
| `.wsp-pkg-status.available` | `--income-soft` box + `--income` text | neutral inline line, `--text-faint` text | Full green box removed; only the 13px check icon is income |
| `.wsp-pkg-status.missing` | `--expense-soft` box + `--expense` text | neutral inline line, `--text-faint` text | Full red box removed; only the 13px warning icon is expense |
| `.wsp-pkg-note` | `--warning` text | `--text-faint` | Secondary note, not a warning banner |
| `.wsp-prereq-panel-icon` | `--accent-soft` bg / `--accent-text` | `--surface-2` / `--text-muted` | Neutral info tile for the "Nginx required" panel |
| `.ws-enabled-card.is-running` / `.is-stopped` | income/warning border mixes (unused legacy rules) | deleted | Dead page-specific colour rules removed |
| Web Server chips (`.ws-chip.ok`, `.ws-chip.accent`, `.ws-chip.off`) | green/blue filled pills on hero, server, available, site and port rows | new neutral `.wsp-chip` + semantic 6px dots/icons | Removes the multi-colour badge mosaic; shared `.ws-chip` CSS kept for other pages |
| Prerequisite check/info/warning icons in chips | coloured icon glyphs | 6px status dot | Same dot language as Home/Docker rows; status word stays visible |

### Kept colours (deliberate, functional, one accent)

| Selector / usage | Colour | Reason |
|---|---|---|
| `.btn.primary` (Install, Add site, Start, site dialog primary) | `--accent` / `--accent-contrast` | The single accent, for primary actions only |
| `.wsp-hero` radial, `.wsp-hero-mark` | `--accent` 13% radial, accent border mix, `--accent-soft`, `--accent-text` | Exact hero identity treatment shared with Servers Overview (`.srv-hero` / `.srv-hero-mark`); one accent |
| `.wsp-alert.danger` | `--expense` / `--expense-soft` border, bg, text | Functional "actions blocked" alert, only shown when a blocking prerequisite is missing; matches app danger/error surfaces |
| `.wsp-kind-warning` (site dialog) | `--warning` / `--warning-soft` | Functional PHP-FPM missing warning in Add/Edit site; unchanged behaviour |
| `.wsp-pkg-status.available > .icon` / `.missing > .icon` | `--income` / `--expense` | Tiny 13px semantic check/warning glyph only; no fill |
| `.status-dot`, `.status-dot.off/.warn/.error` | `--income`, `--text-faint`, `--warning`, `--expense` | Shared 6px status dot language used on Home/Docker; dots only |
| `.ws-cert-warn` | `--warning` text | Expiring-certificate warning (functional, unchanged) |
| `.btn.danger` (Uninstall) / `.icon-button.danger` hover | `--expense` outline / `--expense-soft` hover | Destructive-action semantics, consistent with app danger affordances |
| `.ws-kind-option.active` (site dialog), `.ws-config-item.active` (config dialog) | `--accent-border`, `--accent-soft`, `--accent-text` | Shared selected-state accent (also used by PM2/Databases dialogs); selection is what the accent is for |
| `.link-button`, `.ws-link-button:hover` | `--accent-text` | Text-link affordance; small and standard |
| Neutral surfaces: hero gradient `--surface`→`--surface-2`, hero stat strip 82% surface, action bar 35% surface-2 mix, `--shadow-card` | neutral tokens | Layout depth only, no hue |

## Screenshots

All captured in light + dark from the current frontend build via `frontend/scripts/screenshots.mjs`.

- Before — wide 1440×900: `docs/screenshots/webserver-calm-before/`
  (8 Web Server states × 2 themes: `server-web`, `server-web-available`, `server-web-sites`,
  `server-web-ports`, `server-web-prereq-missing`, `server-web-prereq-missing-available`,
  `server-web-add-site`, `server-web-add-site-php-missing`, plus row/topbar evidence).
- Before — narrow 960×640: `docs/screenshots/webserver-calm-before-narrow/` (same set).
- After — wide 1440×900: `docs/screenshots/webserver-calm-after/` (same set).
- After — narrow 960×640: `docs/screenshots/webserver-calm-after-narrow/` (same set).
- Side-by-side proof (Web server | Docker, same harness, same viewport):
  - `docs/screenshots/webserver-calm-side/side-by-side-light.png`
  - `docs/screenshots/webserver-calm-side/side-by-side-dark.png`

## Behaviour check

The screenshot harness asserts the existing behaviour and all assertions pass:

- Servers / Sites / Ports tabs switch content and the server refresh control stays in Servers.
- Caddy install is disabled with a missing package prerequisite; Apache install is enabled.
- Blocked prerequisites render the danger alert and disable stop/install actions.
- PHP option is disabled when PHP-FPM is missing.
- Add-site dialog, config preview toggle, and all site actions remain in place.

No behaviour changes were made. PM2 was not touched and remains its own page.

## Gates (all green)

- `go test ./...` — PASS (all packages).
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (8 files, 36 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS (`build/bin/Decora.app` rebuilt).

## Note on `wails.json`

`wails.json` still has the unstaged `productVersion` 0.1.0 → 0.2.0 bump from the previous
worktree. It belongs to release bookkeeping, not this redesign, and was left unstaged as
instructed.
