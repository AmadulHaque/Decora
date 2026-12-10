# Implementation notes

This document records how the Serverias-style shell was built, what is real, and what is
still pending. It is intentionally honest about untested paths.

## Architecture

```
React (Wails webview)
  App.tsx                 tab state, theme, branding, confirm-quit dialog
  components/             TabBar, SettingsModal, CommandPalette, forms, UI primitives
  pages/                  Home, FinanceTab, ServerTab, DatabaseTab, NotesTab
  lib/api.ts              typed wrapper over window.go.main.App
  lib/theme.ts            light/dark/system resolution + no-flash cache
  lib/brand.ts            window title and favicon from settings
        │
        ▼
Go (Wails bindings)
  app.go                  desktop services and app lifecycle
  internal/store          SQLite + versioned migrations (0001..0003)
  internal/accounts       accounts CRUD
  internal/ledger         transactions, balances, summaries, cash flow
  internal/categories     categories
  internal/settings       key/value settings
  internal/servers        saved SSH servers (secrets never returned)
  internal/remote         SSH/SFTP/local command execution, overview parsing
  internal/databases      saved DB connections
  internal/dbstudio       PostgreSQL/MySQL/SQLite queries, CSV, roles
  internal/notes          markdown pages
  internal/budgets        budgets + live spend
  internal/loans          read-only loan summary
  internal/tasks          small task list
```

Migrations are embedded and run on launch: `0001_init`, `0002_services`, `0003_tasks`.
The SQLite store uses one connection (`MaxOpenConns(1)`); code that iterates rows must
finish the cursor before issuing another query. This bit the budgets service during
development and is covered by a fix comment.

## Design tokens

`frontend/src/styles/tokens.css` defines the two palettes. Components never hardcode
palette colours; the few `var(--...)` usages in SVG/data views are intentional.

- Light: `#f4f2ed` warm background, `#fbfaf6` surfaces, `#e3ded4` borders.
- Dark: `#16181d` charcoal background, `#1b1e24` surfaces, `#2a2f38` borders.
- Accent: one blue (`#2563eb` light / `#3f82f7` dark) for primary buttons and active states.
- Income/expense use muted green/red for data, never as UI chrome.

Theme is persisted in settings and mirrored to `localStorage` so the inline boot script in
`index.html` can set `data-theme` before React renders (no flash).

## Phase log

1. **Design tokens + tab shell** — token system, top tab bar, theme engine, finance shell,
   screenshot harness.
2. **Home** — migration 0002, servers/databases/notes services, full Home sections, server
   and database forms, notes editor, drag reorder/regroup, JSON import.
3. **Finance** — new dashboard with cash flow, command palette, budgets, tasks, loans,
   backend summaries and tests.
4. **Settings** — General/Security/Updates/Backup, branding, backup via `VACUUM INTO`,
   confirm-quit via Wails `OnBeforeClose`, tests.
5. **Servers / Databases / Notes** — SSH workspace (5a), database workspace (5b), notes
   polish and final verification (5c).

Every phase was built, type-checked, tested, captured in light and dark, merged into
`main`, and pushed.

## Real and tested

- Finance ledger, cash-flow series, budgets, tasks, notes, settings, backups.
- SQLite and markdown helpers, remote overview parsers, local terminal cwd persistence.
- Settings persistence, theme cache, app name/icon application, confirm-quit modal.
- Screenshot harness injects a fake `window.go.main.App` with realistic data; it never
  ships in the app bundle.

## Real but not live-tested here

These paths are compile-checked and unit-tested where possible, but this environment had
no reachable SSH host or PostgreSQL/MySQL server:

- SSH authentication, host-key pinning/mismatch handling, command terminal, SFTP.
- Server overview/service/files/quick-action/read-only sections against a real host.
- PostgreSQL/MySQL query path and the SSH database tunnel.
- Local overview parsing on macOS is exercised indirectly; Linux uses the same commands
  as the SSH overview.

## Deliberately not shipped

- PIN lock and database encryption. A UI PIN would not encrypt the SQLite file, so it is
  documented as absent rather than presented as security.
- Automatic update feed.
- Automatic backup restore picker (manual restore is documented in Settings → Backup).
- Loan creation/payments UI. The Loans page shows real existing loan data.

## Security notes

- SSH host keys use TOFU: the first fingerprint is stored on the server record; later
  mismatches are rejected. A “Forget host key” action clears the pin after a legitimate
  re-key.
- Passwords and key passphrases live in local SQLite and are not part of any public struct
  or JSON response. Tests assert this.
- SFTP file reads are capped at 2 MB and reject binary files.
- CSV import is capped at 5000 rows; SQL result sets at 1000 rows.
- Table and column names are quoted server-side; column types are restricted to a safe
  character set. SQL entered in the SQL tab runs as the connected database user.

## Verification commands

```bash
go test ./...                 # Go packages
cd frontend && npm test       # Vitest (money + markdown)
cd frontend && npm run typecheck
cd frontend && npm run build
cd frontend && node scripts/screenshots.mjs final
```

`docs/screenshots/final` contains every captured screen in light and dark.

## Known limitations / next steps

- Live SSH/SFTP/PostgreSQL/MySQL integration tests against disposable containers.
- A PTY-backed terminal with streaming output instead of command-per-exec.
- Notes: block handles, nested pages UI, backlinks, full-text search.
- Restore picker and backup retention controls.
- Loan creation/payment flows.
- Optional encryption-at-rest or OS keychain for secrets.
- Code-splitting the frontend bundle (Vite warns about a single >500 kB chunk).
