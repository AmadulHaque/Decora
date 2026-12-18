# Databases installer options + embedded SQLite — 2026-12-18

Rechecked the current main then implemented separate installers and embedded SQLite clarity.

## Research: install vs embedded

| Database | Needs install? | Package / service | Notes |
| --- | --- | --- | --- |
| SQLite | **No — embedded file** | Built into Decora (Go SQLite driver); `.db` file | No server service, no daemon, no password, no installer. Shown clearly as **Embedded · no installer needed**; SQLite tab explains it. |
| PostgreSQL | Yes — server engine | `postgresql` / `postgresql` | Existing installer/controls preserved. |
| MySQL | Yes — server engine | `mysql-server` / `mysql` | Separate installer option now explicit; conflicts with MariaDB on the same server. |
| MariaDB | Yes — server engine | `mariadb-server` / `mariadb` | Separate installer option now explicit; shares MySQL-compatible engine/tools; conflicts with MySQL. |
| MongoDB | Yes — server engine | `mongodb-org` / `mongod` | Existing installer now listed in the engine strip. |
| Redis | Yes — cache server | `redis-server` / `redis-server` | Existing installer now listed in the engine strip. |

## What changed

### Backend (`internal/remote/dbmgr.go`)
- Added database install variants per engine (`mysql`, `mariadb`, `postgresql`, `mongodb`, `redis`) with explicit package and service names.
- `DatabaseAction` accepts `install:<variant>`, `uninstall:<variant>` (and control actions with optional variant) via validated `buildDatabaseAction`.
- Status parsing now labels an installed MySQL-compatible engine as **MySQL** or **MariaDB** with the real package (`mysql-server` / `mariadb-server`) based on the detected service.
- Existing `install`/`uninstall` behavior remains for backwards compatibility.
- Tests added for installer variants/scripts (`sh -n` parsed), invalid variants, and MySQL/MariaDB status labels/packages.

### Databases page (`ServerDatabases.tsx`)
- Added a compact **Database engines** strip listing PostgreSQL, MySQL, MariaDB, MongoDB, Redis and SQLite.
  - Installed engines show Running/Stopped and **Manage**.
  - Missing engines show package and **Install <Engine>**.
  - MySQL/MariaDB show the conflict state if the other is installed.
  - SQLite shows **Embedded · no installer needed**, local `.db` file note, no Install button, and **Open**.
- Added a **SQLite** tab showing a compact embedded panel: "No installer needed — SQLite runs inside Decora using a local database file. There is no server service to install or manage."
- MySQL/MariaDB not-installed empty state now offers both **Install MySQL** and **Install MariaDB**.
- Uninstall sends the actual installed variant (`uninstall:mysql` / `uninstall:mariadb`), so removing MySQL does not try to remove the MariaDB package.
- Compact layout: 3-column installer grid on desktop, 2 columns below 1100px, 1 column below 780px; no oversized elements or overflow.

## Verification (live window + light + dark)

Harness assertions:
- 6 installer options with all expected names; SQLite has embedded/no-installer copy and no Install button.
- Grid has multiple rows, max 3 columns, no card/text clipping or horizontal overflow.
- SQLite tab renders embedded panel with no Install action.
- MySQL/MariaDB empty state offers both installers; clicking **Install MariaDB** sends `install:mariadb`, updates to MariaDB running, and shows MySQL conflict copy.
- Installing MongoDB sends `install:mongodb` and updates to MongoDB running.
- PostgreSQL tab and existing Databases create dialog flow still pass.

Screenshots:
- 1440×900: `docs/screenshots/databases-installers-2026-12-18/` (10 light/dark captures)
- 1280×800 live window: `docs/screenshots/databases-installers-live-2026-12-18/` (10)
- 960×640 narrow: `docs/screenshots/databases-installers-narrow-2026-12-18/` (10)
- Main-flow regression limited to Databases: `docs/screenshots/databases-regression-2026-12-18/` (4)

Key names: `databases-installers-*`, `databases-sqlite-*`, `databases-mysql-options-*`, `databases-mariadb-installed-*`, `databases-postgresql-*`.

## Gates

- `gofmt -l .` clean; `go vet ./...` clean; `go test ./...` pass.
- Frontend `tsc --noEmit` pass; 10 files / 46 tests pass; `npm run build` pass.
- `make build` pass.
- Full personal flow regression exit 0 (only the intentional simulated-crash recovery test logs).

Base: `66bf324` (main)
