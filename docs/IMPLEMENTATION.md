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
  internal/budgets        budgets + live spend (soft delete, current period)
  internal/bills          recurring bills, due states, mark-paid ledger entry
  internal/goals          savings goals and contribution history
  internal/loans          people, loans, repayments, write-off, ledger sync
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
- Accent: one emerald-teal (`#007264` light / `#009b70` dark, brand family `#007264–#009b70`) for primary buttons, active states and focus.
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
6. **Finance owner pass** — reliable transaction delete with in-app confirms, Trash with
   restore/bulk permanent purge and explicit loan handling, account delete guard/archive
   warning/edit/unarchive, full loans flow, searchable inline-create categories, modal
   presence/focus restore, toasts/undo, skeletons, stale-while-revalidate instead of
   full-page remounts, and the redesigned New Entry switch. Built on
   `feature/finance-delete-trash-loans-smoothness`; awaiting owner verification before
   merge.

Phases 1–5 were merged into `main` and pushed. Phase 6 deliberately stays on its feature
branch until the owner reviews the screenshots and the real-app check.

7. **Finance completeness follow-up** — Trash moved to the bottom below Reports; Home is a
   singleton tab with duplicate restoration collapsed; Bills & reminders with one-paid
   guard and dashboard reminders; Savings goals with contributions/withdrawals; current-
   period monthly/weekly/yearly budgets with edit; Reports trend, account-wise and loan
   summaries; Dashboard loan cards; transaction search/filters. Also on
   `feature/finance-delete-trash-loans-smoothness`, one commit per item, not merged.
8. **Decora shell round** — rename to Decora with safe legacy data copy; Your services
   enable/disable with a Home service hub and migration by used data; proper Settings cog;
   blank-app root cause (nil dashboard slices) plus error boundary/recovery and client
   error log; native window title bar/resize/fullscreen options; Saved indicator and
   saving facts in Settings. On the earlier shell feature branch, one commit per item.
9. **Decora rename (2026-12-17)** — Daystack → Decora across UI, packaging, release
   artifacts, backups, docs and defaults; crash-safe copy-verify data migration from
   `Daystack/data` and `AmarHisab/data`; keychain service migration `daystack.*` →
   `decora.*` (fail closed, old entries kept); personal/public finance edition split;
   bundle ID and `hisab.db` kept. Audit: `docs/verification/rename-decora-audit-2026-12-17.md`.

10. **Deploy smooth redesign (2026-12-17)** — 8-stage flow (Source, Stack, Services, Folder,
    Scripts, Checks, GitHub Actions, Review), Deploy home/project/history/settings screens,
    bundled Simple Icons brand marks, stack-aware service suggestions and inline configure/
    Test connection, create confirm, explicit local zip/GitHub repo scan, async queued deploy
    jobs with Wails event stream, per-step progress/log/times, lock attach, interrupted-job
    recovery, health gate before symlink switch, deploy-project persistence migration 0011
    and tests. Branch `feature/deploy-smooth` (push + PR only; owner reviews before merge).

## Real and tested

- Finance ledger, cash-flow series, budgets, tasks, notes, settings, backups.
- Transaction soft delete/restore, bulk restore, permanent purge, and loan-linked
  repayment handling (explicit `loan_payments` cleanup; active loan principals guarded).
- Loans — people search/create, atomic loan + ledger entry creation, instalment
  repayments with ledger sync, write-off, and guarded soft delete.
- Account delete guard (no transactions allowed), archive balance warning, edit/unarchive.
- Bills: due/overdue/due-soon/paid states, CRUD, and mark-paid that refuses a second
  payment for the same period (tested).
- Goals: target/deadline CRUD, contribution history, withdrawal and progress (tested).
- Budgets: current calendar period for monthly/weekly/yearly, period ranges returned to
  the UI and edit support (tested).
- Reports: six-month trend, per-account monthly income/expense/net, loan summary.
- Transactions: search by note/category/account, kind, category, account, and date range
  (tested).
- Decora rename: Wails bundle/app name, default brand, docs and release naming; legacy
  `Daystack/data` and `AmarHisab/data` are copied (never deleted), old keychain entries
  are migrated to `decora.*`, and `hisab.db` is retained for compatibility.
- Your services: enable/disable persisted in settings, last-service guard, Home cards and
  collapsible sections; migration enables Finance plus services with existing data.
- Blank-app fix: Dashboard nil slices now encode as arrays; React error boundary + global
  recovery bar; client errors append to `client-errors.log`.
- Saving: immediate writes, WAL/synchronous NORMAL, last-saved time in Settings, Notes
  700 ms debounce + blur save. Backups and restore remain manual.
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

`docs/screenshots/finance-2026-12-11` contains the finance/Home/settings captures in light
and dark. `docs/verification/window-behavior-2026-12-11.txt` records the native window
bounds checks. `docs/screenshots/final` contains the earlier phase 5 capture set.

## Known limitations / next steps

- Live SSH/SFTP/PostgreSQL/MySQL integration tests against disposable containers.
- A PTY-backed terminal with streaming output instead of command-per-exec.
- Notes: block handles, nested pages UI, backlinks, full-text search.
- Goals are earmarked savings: contributions and withdrawals update the goal and its
  history but do not create ledger transactions.
- Restore picker and backup retention controls.
- Optional encryption-at-rest or OS keychain for secrets.
- Code-splitting the frontend bundle (Vite warns about a single >500 kB chunk).
