# Decora

A calm, local desktop workspace for servers, databases, personal finance and notes — one
app, one window, one stack.

![Home — light](./docs/screenshots/decora/home-light.png)

| Finance | Server workspace |
|---|---|
| ![Finance dashboard](./docs/screenshots/final/finance-dashboard-light.png) | ![Server overview](./docs/screenshots/final/server-tab-dark.png) |
| ![Database workspace](./docs/screenshots/final/database-table-light.png) | ![Notes editor](./docs/screenshots/final/notes-editor-light.png) |

## What it is

Decora is a Wails desktop app. Everything is stored in a local SQLite database: no
account, no cloud, no network calls unless you explicitly connect to a server or a
database.

The shell follows the Serverias-inspired design language:

- soft charcoal dark theme and warm off-white light theme
- thin 1px borders, compact rows, small type
- one emerald-teal accent (`#007264–#009b70` brand family) for primary actions and active states
- no gradients or saturated chrome
- English UI; user data (including Bengali) is stored and shown exactly as entered
- prices stay in ৳ BDT

## Features

### Shell

- Top tab bar with Home, Finance, per-server tabs, per-database tabs, Notes, a `+` menu
  and a proper Settings gear. No title row above the tabs.
- Tabs close individually; closing the window with tabs open can ask for confirmation.
- Home is a "Your services" hub: only enabled services get a card and a full section;
  Services can be enabled/disabled in Settings (at least one stays on), and existing
  servers/databases/notes are enabled automatically on upgrade.
- Home sections collapse, and a subtle Saved indicator shows the last successful write.

### Servers

- Saved SSH connections with password or private-key auth, groups, drag reorder/regroup
  and JSON import.
- Trust-on-first-use host-key pinning, with a “Forget host key” recovery action.
- Overview from real commands: CPU load, memory, swap, uptime, service status, disks,
  system details and IPv4 interfaces.
- Local and SSH terminals backed by real PTY sessions: tab completion, history, Ctrl+C,
  `su`/`sudo su`, copy/paste, multiple tabs and a searchable command library with saved
  snippets. The prompt shows the live `user@host:path` after `cd` or a user switch.
- SFTP file browser with navigation, text preview and save.
- Quick actions for package updates, automatic updates, service restarts, power, firewall,
  SSH login/port, fail2ban, malware scans, ICMP, swap, OOM guard, BBR, open-file and
  inotify limits, disk cleanup, journal size, hostname, time zone and clock sync — every
  control runs a real command with confirmation for destructive changes.
- Docker workspace: containers, images, volumes and networks with start/stop/restart,
  logs, pull, run, inspect and network creation, disk usage and prune tools, plus a
  one-click Docker Compose app catalog (install, start, stop, update, remove).
- Web server workspace: Nginx, Apache, Caddy, OpenLiteSpeed, Lighttpd plus **Uvicorn**
  and **Gunicorn** (Python 3 + pip prerequisites, install/uninstall, configure port,
  workers and app path/module, start/stop/restart, service log).
- Databases, runtimes, cron, processes, users and firewall sections.

### Deploy

- Smooth 8-stage deployment flow: Source (GitHub repo or local zip), Stack with real brand
  icons, Services (Database, Redis, shared Storage, Nginx, Queue worker, Scheduler with
  stack-aware suggestions, Test connection, explicit create confirm), Folder (Managed
  releases or Simple), Scripts (Before/After with stack suggestions), Checks (optional health
  URL, keep releases, failure alert), GitHub Actions templates, final Review with one
  **Deployment** button and a quiet **Skip to Deployment** fast lane.
- Deploy home with project cards, one-click Redeploy, project page, local History with
  rollback confirm, Project settings, async queued deployments with live step progress,
  elapsed times, toggleable live log, retry, rollback on failure, deploy lock, 5-minute
  script timeout, health-check gate before the live symlink switch, managed rollback-safe
  releases, and secrets kept in the OS keychain + shared `.env` only.
- Python deploy: detects `requirements.txt`/`pyproject.toml` and FastAPI → Uvicorn or
  Flask/Django → Gunicorn, builds a per-release virtualenv, starts an isolated systemd
  service on an auto-picked free port, writes the nginx reverse proxy and access URL,
  and manages start/stop/restart/logs on the project page. Review runs a plain
  missing-prerequisite list with one-click Apply fix; folder path/name can be set right
  on the Stack stage with **Review & deploy**.

### Databases

- PostgreSQL, MySQL/MariaDB and SQLite.
- Direct connections or through a saved SSH server (local forwarded tunnel).
- Database/schema selectors, table filter with row counts and table preview.
- SQL runner with result table, duration and a 1000-row cap.
- Roles listing, CSV export and CSV import (5000-row cap), and a new-table builder.

### Finance

- Dashboard with command search (`⌘K` / `Ctrl+K`), refresh, four stat cards, savings
  progress, six-month cash-flow chart, recent transactions with row actions, accounts and
  budgets.
- Transactions with in-app delete confirmation, edit, undo toast and a Trash page with
  select-all, restore and permanent bulk purge. Loan-linked repayments are handled
  explicitly, never by a silent cascade.
- Accounts: create, edit, archive with a non-zero balance warning, unarchive and delete
  only when the account has no transactions.
- Loans: people search/create, money lent or borrowed, instalment repayments with dates
  and amounts, write-off, and guarded soft delete. Loan and repayment entries write the
  ledger atomically.
- New Entry with a large expense/income switch, searchable categories and inline category
  creation. Saves show a spinner/Saving… state and a success toast; pages revalidate in
  place without remounting or losing scroll.
- Transactions search and filters: text, category, type, account and date range, with a
  one-click clear.
- Bills & reminders: recurring or one-time bills, due/overdue/due-soon states, one-tap
  mark-paid that writes exactly one ledger expense per period, and a dashboard reminder.
- Savings goals: targets and deadlines, contributions with history, withdrawal, progress
  bars and account links.
- Reports: six-month income/expense trend, account-wise summary, loan position and
  category breakdown.
- Budgets with live spend, warnings, current-period measurement (monthly/weekly/yearly),
  edit and undoable soft delete; tasks.
- ৳ formatting with optional Bengali numerals.

### Notes

- Local markdown pages with search, autosave, `⌘S`, word count, preview and a toolbar.
- Headings, lists, task lists, quotes, code fences, links and inline formatting.
- Safe rendering: raw HTML is escaped; links are limited to `http`, `https` and `mailto`.

### Settings

- Light / Dark / Match system, persisted with a no-flash boot script.
- Editable brand name and icon (no fixed product logo) applied to the window title, Home,
  Settings, about and favicon.
- Backup-now with consistent SQLite snapshots, backup list and data-folder reveal.
- Honest Security and Updates pages: PIN lock/encryption and automatic updates are not
  shipped, and the app says so instead of showing fake controls.

## Real vs pending

| Area | Status |
|---|---|
| Finance ledger, trash, loans, bills, goals, budgets, reports, tasks, notes, backups, settings | Real and exercised by tests |
| Local and SSH terminals | Real PTY sessions; local PTY unit tested, SSH verified against a live Ubuntu host |
| SSH server operations | Implemented with `x/crypto/ssh`; needs a reachable host to verify end-to-end |
| Server quick actions | Real read/write commands over SSH; privileged actions need root or passwordless sudo |
| SFTP files | Implemented; needs a reachable host |
| SQLite database workspace | Real and end-to-end tested |
| PostgreSQL / MySQL workspace and SSH tunnels | Implemented; needs live servers to verify |
| Settings → Restore | Manual restore documented; automatic picker is pending |
| PIN lock / database encryption | Not shipped |
| Automatic update feed | Not shipped |

See [docs/IMPLEMENTATION.md](./docs/IMPLEMENTATION.md) for architecture and the phase log.

## Stack

- Go 1.27, Wails v2
- React 19, TypeScript, Vite
- SQLite (modernc.org/sqlite)
- `golang.org/x/crypto/ssh` and `github.com/pkg/sftp`
- `pgx` and `go-sql-driver/mysql`
- Playwright for the visual verification harness

## Develop

Prerequisites: Go 1.22+, Node 20+, Wails CLI.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
export PATH="$PATH:$(go env GOPATH)/bin"

make dev             # Wails dev (hot reload)
make test            # Go tests + Vitest
make build           # production bundle (personal edition, includes Finance)
make build-public    # production bundle (public edition, excludes Finance)
make release-macos   # both universal DMGs -> release/
```

Editions: the **personal** build includes Finance exactly as before. The **public**
build excludes Finance from service metadata, navigation, defaults and Settings →
Connection, and rejects Finance APIs. Release artifacts are named identically:
`release/Decora-<version>-macos-universal.dmg` (personal) and
`release/Decora-<version>-macos-universal-public.dmg` (public).

Frontend-only:

```bash
cd frontend
npm install --include=dev
npm run dev
npm run build
npm test
npm run typecheck
```

Screenshots (both themes):

```bash
cd frontend
npm run build
node scripts/screenshots.mjs final
# -> ../docs/screenshots/final
```

## Data & privacy

- macOS: `~/Library/Application Support/Decora/data/hisab.db`
- Windows: `%APPDATA%\Decora\data\hisab.db`
- Linux: `~/.config/Decora/data/hisab.db`
- Set `DECORA_DATA_DIR` (or legacy `DAYSTACK_DATA_DIR`) to use another folder during development.

On first launch as Decora, if a `Decora/data` database does not exist, a legacy
`Daystack/data` (or older `AmarHisab/data`) folder with `hisab.db` is copied — never moved
or deleted — into `Decora/data` after verifying the SQLite copy opens with matching table
row counts; partial or stale copies are redone. The database filename remains `hisab.db`
for compatibility, and old `Daystack-*.db` backups in `backups/` still restore. Saved
credentials and OAuth secrets migrate from `daystack.*` keychain services to `decora.*`
(read-old → write-new → verify read-back; old entries are never deleted). The existing
bundle identifier `com.amadulhaque.daystack` is kept for OS identity across the rename,
and the GitHub repository name/URL is unchanged pending the owner's decision.

SSH and database credentials are stored in that local SQLite file and are never returned
by the app API. There is no encryption-at-rest and no PIN lock in this build; the file is
protected by your operating-system user account. Backups are local files in
`<data>/backups`.

Actions write immediately to SQLite (WAL journal, synchronous NORMAL) before their toast;
Notes use a 700 ms typing debounce and save on blur. The top bar shows the last successful
save. Backup-now and restore are manual in this build. A render or unhandled error shows a
recovery screen/bar with Go Home and Reload instead of leaving a blank window.

## Project layout

```
main.go                 Wails entry point, window, close confirmation
app.go                  Wails bindings and desktop services
internal/
  accounts/ ledger/     finance ledger
  budgets/ loans/ tasks/
  categories/ money/ settings/
  servers/              saved SSH connections
  remote/               SSH, SFTP, local terminal, server overview
  databases/ dbstudio/  saved database connections and SQL workspaces
  notes/                markdown pages
  store/                SQLite migrations and store
frontend/src/
  components/           shell, settings, forms, shared UI
  pages/                Home, Finance, Server, Database, Notes
  pages/server/         server workspace panels
  lib/                  api, types, theme, brand, markdown
  styles/               tokens and app styles
docs/                   design/technical docs and screenshots
```

## License

License to be chosen by the project owner before the public release.
