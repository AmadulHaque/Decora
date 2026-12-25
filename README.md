# Decora

Manage your servers from one calm desktop app — SSH, terminals, Docker, web servers,
deploys, databases, backups and notes in a single window.

Free, open source and unlimited. No account, no subscription, no paid tiers.

![Decora home — light](./docs/assets/screenshots/home-light.png)

## Screenshots

**1. Home — services hub.** Servers, databases and notes in one calm place; saved SSH
servers stay grouped and ordered the way you set them up.

![Home — dark](./docs/assets/screenshots/home-dark.png)

**2. Server overview.** CPU, load, memory, swap, uptime, disks, service status, system
details and interfaces read from real commands, with one click into every workspace
section.

![Server overview](./docs/assets/screenshots/server-overview-dark.png)

**3. Quick actions.** Everyday server automation from one panel — package updates, service
restarts, firewall, SSH, fail2ban, swap, BBR, open-file limits, disk cleanup and more,
each with confirmation for destructive changes.

![Quick actions](./docs/assets/screenshots/quick-actions-dark.png)

**4. Terminal.** Real PTY sessions over SSH (or local) with tab completion, history,
`su`/`sudo su`, multiple tabs and a searchable command library.

![Terminal](./docs/assets/screenshots/terminal-dark.png)

**5. Files (SFTP).** Browse, upload, download, rename, set permissions, and preview or save
text files on the server.

![Files — SFTP](./docs/assets/screenshots/files-sftp-dark.png)

**6. Docker.** Containers, images, volumes and networks with logs, pull/run, inspect,
prune tools and a one-click Compose app catalog.

![Docker](./docs/assets/screenshots/docker-dark.png)

**7. Web server.** Nginx, Apache, Caddy, OpenLiteSpeed and Lighttpd, plus **Uvicorn** and
**Gunicorn** for ASGI/WSGI Python apps.

![Web server](./docs/assets/screenshots/web-server-dark.png)

**8. Deploy.** A guided 8-stage deployment flow for GitHub repositories or local archives,
from stack detection through services, scripts, checks and review.

![Deploy](./docs/assets/screenshots/deploy-dark.png)

**9. Databases.** Server database engines, databases and users alongside SQL workspaces
for PostgreSQL, MySQL/MariaDB and SQLite.

![Databases](./docs/assets/screenshots/databases-dark.png)

**10. Cron jobs.** User crontabs and system cron with variables and scheduled jobs in a
readable editor.

![Cron jobs](./docs/assets/screenshots/cron-dark.png)

**11. Backups.** Scheduled database and file backups to the server folder, local folder,
S3-compatible storage or Google Drive, with retention and run history.

![Backups](./docs/assets/screenshots/backups-dark.png)

**12. Settings.** Light/Dark/Match system, editable branding, service toggles, honest
security and update pages, and local SQLite backups.

![Settings](./docs/assets/screenshots/settings-dark.png)

**13. Notes.** Local markdown pages with folders, search, autosave, word count and a safe
rendered preview.

![Notes](./docs/assets/screenshots/notes-dark.png)

## What it is

Decora is a Wails desktop app for day-to-day server work. Everything you create — saved
connections, notes, settings and backup jobs — lives in a local SQLite database. There is
no account and no cloud service behind it; Decora only contacts the servers, databases or
optional sync/storage services you explicitly configure.

The UI follows a quiet, compact design language:

- soft charcoal dark theme and warm off-white light theme
- thin 1px borders, compact rows and small type
- one emerald-teal accent for primary actions and active states
- no gradients or saturated chrome
- English UI; your notes and labels are stored and shown exactly as entered

## Features

### Servers & automation

- Saved SSH connections with password or private-key auth, groups, drag reorder/regroup and
  JSON import.
- Trust-on-first-use host-key pinning, with a **Forget host key** recovery action.
- Overview from real commands: CPU load, memory, swap, uptime, service status, disks,
  system details and IPv4 interfaces, plus a modules panel that jumps to each section.
- Quick actions for package updates, automatic updates, service restarts, power, firewall,
  SSH login and port, fail2ban, malware scans, ping replies, swap, OOM guard, BBR,
  open-file and inotify limits, disk cleanup, journal size, hostname, time zone and clock
  sync — every control runs a real command, with confirmation for destructive changes.
- SFTP file browser with navigation, upload/download, new folder and file, cut/copy/paste,
  rename, permissions, hidden files, text preview and save.
- SSH keys: generate or import keys, install public keys on servers and view remote
  authorized keys.
- Runtimes, PM2, Cron jobs, Processes, Users & groups and a Firewall view with UFW or
  iptables.

### Terminal

- Local and SSH terminals backed by real PTY sessions: tab completion, history, Ctrl+C,
  `su`/`sudo su`, copy/paste, multiple tabs and a searchable command library with saved
  snippets.
- The prompt shows the live `user@host:path` after `cd` or a user switch.

### Docker

- Containers, images, volumes and networks with start/stop/restart, logs, pull, run,
  inspect, network creation, disk usage and prune tools.
- One-click Docker Compose app catalog with install, start, stop, update and remove.

### Web server

- Nginx, Apache, Caddy, OpenLiteSpeed and Lighttpd install and service controls.
- **Uvicorn** and **Gunicorn** support with Python 3 + pip prerequisites: install/uninstall,
  configure port, workers and app path/module, start/stop/restart and service log.
- Sites, ports and server configuration views for the active web server.

### Deploy

- Guided 8-stage deployment flow: Source (GitHub repository or local zip), Stack, Services
  (database, Redis, shared storage, Nginx, queue worker, scheduler, test connection,
  explicit create confirm), Folder (managed releases or simple), Scripts (before/after),
  Checks (optional health URL, keep releases, failure alert), GitHub Actions templates and
  final Review — with one **Deployment** button and a **Skip to Deployment** fast lane.
- Deploy home with project cards, one-click Redeploy, a project page, local history with
  rollback confirmation and project settings.
- Queued deployments with live step progress, elapsed times, toggleable live log, retry,
  rollback on failure, deploy lock, 5-minute script timeout, health-check gate before the
  live symlink switch and rollback-safe managed releases.
- Stacks include Laravel, Next.js, WordPress, Go, Rust, Rails, Spring Boot, .NET, Node.js,
  Python, PHP, static sites and Docker.
- The GitHub token lives in the OS keychain; generated server secrets stay in the shared
  `.env` on your server.
- Python deploys detect `requirements.txt` / `pyproject.toml` and FastAPI → Uvicorn or
  Flask/Django → Gunicorn, build a per-release virtualenv, start an isolated systemd
  service on an auto-picked free port, write the nginx reverse proxy and access URL, and
  manage start/stop/restart/logs on the project page. Missing prerequisites are listed
  plainly with one-click fixes.

### Databases

- PostgreSQL, MySQL/MariaDB and SQLite connections, direct or through a saved SSH server
  using a local forwarded tunnel.
- Server database panel for installed engines, databases and users, including engine
  install and database + user creation.
- Database workspace with database/schema selectors, table filter with row counts, table
  preview, SQL runner with a result table, duration and row cap, roles listing, CSV export
  and import, and a new-table builder.

### Backups

- Scheduled backup jobs for databases and files, with manual **Run now** and **Run all due**.
- Destinations: a folder on the server, a local folder, both, S3-compatible storage or
  Google Drive. Stored credentials and service-account keys live in the OS keychain.
- Retention by count and days, clean-now, run history, missed-backup reminders and a clear
  attention list when a job fails.

### Notes

- Local markdown pages with folders, search, autosave, `⌘S`, word count, preview and a
  formatting toolbar.
- Headings, lists, task lists, quotes, code fences, links and inline formatting.
- Safe rendering: raw HTML is escaped; links are limited to `http`, `https` and `mailto`.
- Optional Notes Google Drive sync is owner-configured and manual: notes stay in local
  SQLite first, and Decora never contacts Google until you save the config and click
  Connect notes. The OAuth client secret and refresh token are keychain-only.

### Settings

- Light / Dark / Match system, persisted with a no-flash boot script.
- Editable brand name and icon applied to the window title, Home, Settings, About and
  favicon.
- Choose which services stay enabled on Home (Servers, Databases, Notes — at least one
  stays on).
- Backup-now with consistent SQLite snapshots, a backup list and a data-folder reveal.
- Honest Security and Updates pages: PIN lock/encryption and automatic updates are not
  shipped, and the app says so instead of showing fake controls.

## Install

### macOS

Download the direct DMG:

[Decora 0.3.13 — macOS universal](https://github.com/AmadulHaque/Decora/releases/download/v0.3.13/Decora-0.3.13-macos-universal-public.dmg)

Open the DMG and drag Decora into Applications.

**Gatekeeper:** if macOS blocks the first launch, right-click (or Control-click) the Decora
app in Applications and choose **Open**.

### Windows

Not yet — planned later.

## Honest limitations

- **PIN lock and app-level encryption-at-rest are not shipped.** The local SQLite database
  is protected by your operating-system user account.
- **Credentials are stored in the OS keychain, not in SQLite.** SSH passwords and key
  passphrases, database passwords, SSH key passphrases, backup S3/Google Drive credentials,
  the deploy GitHub token, and Google OAuth client secrets and refresh tokens are kept in
  the operating system keychain (macOS Keychain, Windows Credential Manager, Linux Secret
  Service) and are never returned by the app API.
- **No automatic updates.** Updates are installed manually; your database and settings stay
  in the data folder and are picked up by the new build.
- **Restore is manual.** Quit the app, replace `hisab.db` with a backup file, then relaunch;
  the automatic restore picker is still pending.
- **Local backups are manual snapshots.** Backup-now and restore are manual in Settings;
  server backup jobs are scheduled separately.
- **Live verification.** SQLite workspaces and local PTY terminals are exercised by tests.
  SSH operations, SFTP, PostgreSQL/MySQL workspaces and SSH tunnels are implemented but need
  a reachable server or live database to exercise end-to-end.

## Data & privacy

App data lives in a local SQLite database named `hisab.db` (the filename is kept for data
compatibility):

- macOS: `~/Library/Application Support/Decora/data/hisab.db`
- Windows: `%APPDATA%\Decora\data\hisab.db`
- Linux: `~/.config/Decora/data/hisab.db`

Set `DECORA_DATA_DIR` (or legacy `DAYSTACK_DATA_DIR`) to use another folder during
development. Actions write immediately to SQLite (WAL journal, synchronous NORMAL) before
their toast; Notes use a 700 ms typing debounce and save on blur. Force quitting keeps
committed writes, and only the last Notes keystrokes (up to 700 ms) can be lost.

Backups created from Settings are local files in `<data>/backups`. Legacy Daystack/AmarHisab
data folders are copied — never moved or deleted — into the Decora folder on first launch
after verifying the SQLite copy. The app shows a recovery screen or bar with Go Home and
Reload if a render or unhandled error occurs instead of leaving a blank window.

## Tech stack

- Go 1.27, Wails v2
- React 19, TypeScript, Vite
- SQLite (`modernc.org/sqlite`), OS keychain via `go-keyring`
- `golang.org/x/crypto/ssh` and `github.com/pkg/sftp`
- `pgx` and `go-sql-driver/mysql`
- Playwright for the visual screenshot harness

## Develop

Prerequisites: Go 1.27.4+ (see `go.mod`), Node 20+, Wails CLI.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
export PATH="$PATH:$(go env GOPATH)/bin"

make dev
make test
make lint
make build-public
```

Frontend-only:

```bash
cd frontend
npm install --include=dev
npm run dev
npm run build
npm test
npm run typecheck
```

## Project layout

```
main.go                 Wails entry point, window, close confirmation
app.go                  Wails bindings and desktop services
internal/
  servers/ sshkeys/     saved SSH connections and SSH keys
  remote/               SSH, SFTP, local terminal, server overview, quick actions
  deploy/               deployment flow, stacks, Python/Docker deploys
  backups/              scheduled server backup jobs and destinations
  databases/ dbstudio/  saved database connections and SQL workspaces
  notes/ notessync/     markdown pages and optional Google Drive sync
  settings/ store/      settings and SQLite migrations
frontend/src/
  components/           shell, settings, dialogs, shared UI
  pages/                Home, Server, Database, Notes
  pages/server/         server workspace panels
  lib/                  api, types, theme, brand, markdown
  styles/               tokens and app styles
docs/assets/screenshots README screenshots
```

## Contributing

Contributions are welcome — read [CONTRIBUTING.md](./CONTRIBUTING.md) for the workflow,
prerequisites and PR expectations. Good first issues are labeled in the issue tracker.

## License

MIT — see [LICENSE](./LICENSE). Copyright (c) 2026 Amadul Haque.
