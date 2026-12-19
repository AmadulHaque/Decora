# Web Server Python app servers + Deploy Python — 2026-12-19

Branch: `main` · version `0.3.12`

## What changed

### 1. Web Server — Uvicorn and Gunicorn

- Added **Uvicorn** and **Gunicorn** to the Web Server page like the other servers:
  status (running/stopped, version, configured), install via pip, uninstall, boot state
  through their isolated systemd units `decora-uvicorn` and `decora-gunicorn`.
- Web Server status now reports **Python 3** and **pip** prerequisites. They only block
  the Python app servers (install/start/configure); Nginx/Apache/Caddy and other web
  servers stay usable when Python is missing.
- Configure dialog on installed Uvicorn/Gunicorn cards: app path or module
  (`main:app`, `/var/www/app/main.py:api`, Django `wsgi:application`), working folder,
  port, workers. Saving writes `/etc/decora/<engine>.env`, an isolated systemd unit
  (`/etc/systemd/system/decora-<engine>.service`), daemon-reloads, enables and restarts
  it, then verifies it stays active. Start/stop/restart and **Service log** (journal)
  work from the same card.
- UI is compact, English only, on the existing neutral `wsp-*` tokens, verified light
  and dark.

### 2. Deploy Python stack

- **Detection** from `requirements.txt`, `pyproject.toml`, `Pipfile`, `manage.py` and
  source markers in both zip scan and GitHub repository scan:
  - FastAPI (`fastapi`/`starlette`) → **Uvicorn**
  - Flask → **Gunicorn**
  - Django → **Gunicorn** with `<project>.wsgi:application`
  - fallback to entry-file detection (`main.py`, `app.py`, `wsgi.py`).
- **Auto build** creates a per-release `.venv`, installs `requirements.txt`, or
  `pyproject.toml` (with a PEP 621 / Poetry dependency fallback), ensures the selected
  engine is installed in the venv, and runs `manage.py migrate` for Django.
- **Auto serve** step (`Starting the Python app`):
  - isolated systemd unit per project (`decora-py-<slug>.service`, runs as the deploy
    user when not root, `Restart=always`),
  - auto-picked free app port in 8000–8999 persisted in `deploy_python_runtimes` and
    reused on redeploy (idempotent), skips ports already used by Decora projects or the
    server,
  - nginx reverse proxy vhost written and reloaded; auto free external port or the
    configured nginx domain; UFW port allow; local readiness wait and HTTP 200 check,
  - saves the access record so the project page shows **Live** URL, Open and Copy.
- **Project page**: new **Python runtime** card with engine, app, listen address/workers,
  service name, command, Refresh status, View logs, Start/Stop/Restart.
- **Minimal clicks**: Stack stage shows detected framework → engine, app, dependency,
  port and nginx auto-setup, with **Folder path** and **Folder name** right there and
  **Review & deploy** to jump straight to Review. Python projects no longer require a
  manual nginx service confirmation.
- **Missing prerequisites**: Review runs preflight automatically for Python and lists
  plain missing items (nginx, Python 3, pip, python3-venv, systemd, folder permissions)
  with **Apply fix & continue** one-click fix (installs python3/python3-pip/python3-venv
  and nginx, enables nginx, creates the folder, sets ownership) or **Copy fix commands**
  when no root/sudo is available. Deploy start also re-checks preflight so raw permission
  errors cannot surface mid-deploy.
- **Safety on failure**: managed deploys only switch the `current` symlink before the
  serve step; if serve fails, the previous release symlink is restored and the service
  restarted (or stopped on a first deploy). Per-project deploy lock remains.

### Files

- Backend: `internal/remote/webserver.go`, `internal/deploy/python.go` (new),
  `internal/deploy/{github,jobs,preflight,projects,steps,templates,types,zip}.go`,
  `internal/store/migrations/0020_deploy_python.sql` (new), `app.go`.
- Frontend: `frontend/src/pages/server/ServerWebServer.tsx`,
  `frontend/src/pages/server/ServerDeploy.tsx`,
  `frontend/src/pages/server/deploy/deployMeta.ts`, `frontend/src/lib/{api,types}.ts`,
  `frontend/src/styles/app.css`.
- Verification harness: `frontend/scripts/screenshots.mjs` (PYTHON_SHOTS flow + mocks).

## Tests / gates

- `gofmt -l .` clean; `go vet ./...` clean; `go test ./...` PASS.
  - New remote tests: Python prereq parsing, `PYSRV` status/version/start command,
    Python action scripts, configure script validation + bash syntax, injection rejection.
  - New deploy tests: framework/app detection for FastAPI/Flask/Django/fallback and zip
    scan fields; Python serve script bash syntax for Uvicorn/Gunicorn + nginx proxy;
    managed/simple step ordering (`serve` after `switch` in managed, health after serve);
    port selection/idempotent runtime persistence + cascade delete; Python preflight
    parsing and fix commands; remote inspect script run against real Python on a Django
    fixture; runtime command/vhost helpers.
  - Store migration test updated to 20 migrations.
- `cd frontend && npm run typecheck` PASS; `npm test` PASS (11 files, 50 tests);
  `npm run build` PASS.
- `make build` PASS (Wails native app `build/bin/Decora.app`).
- Visual harness:
  - `PYTHON_SHOTS=1 VIEWPORT=1440x900 node scripts/screenshots.mjs python-easy-2026-12-19`
    — 22 light/dark screenshots in `docs/screenshots/python-easy-2026-12-19/`.
    Assertions cover Uvicorn configured + Configure dialog saves port/workers, Gunicorn
    available/install and installed not-configured states, Python prerequisite missing
    blocks Gunicorn install with alert, Python project page runtime card + logs + stop
    action, Python repo detection, quick Folder path/name panel, Review preflight missing
    list + Apply fix & continue reaching the deploy screen with the `Starting the Python
    app` step.
  - `DESIGN_SHOTS=1 VIEWPORT=1440x900` — 38 light/dark design screenshots, no horizontal
    overflow, in `docs/screenshots/design-python-recheck-2026-12-19/`.
  - `DEPLOY_SHOTS=1 VIEWPORT=1440x900` — existing 52 deploy flow screenshots still pass,
    in `docs/screenshots/deploy-python-recheck-2026-12-19/`.

## Where the owner clicks in Decora

- **Uvicorn / Gunicorn install + configure**: Server → **Web server** → **Servers** →
  *Available to enable* → **Install** on Uvicorn/Gunicorn → **Configure** on the installed
  card (app path/module, working folder, port, workers) → **Save & start**.
  Start/Stop/Restart and **Service log** are on the same card.
- **Deploy Python**: Server → **Deploy** → **New deployment** → GitHub repo or local zip
  → Stack auto-detects Python with FastAPI → Uvicorn or Flask/Django → Gunicorn (or pick
  **Python**) → set **Folder path** / **Folder name** in the Python panel → **Review &
  deploy** → if prerequisites are missing use **Apply fix & continue** (or Copy fix
  commands) → **Deployment**. Project page → **Python runtime** card for status, logs,
  start/stop/restart; **Access** card shows the live URL.

## Honest limits

- Live SSH end-to-end Python deploy was not run against the owner's server in this task;
  no server credentials/keychain entries were read, exported or modified. Backend
  scripts are shell-syntax checked, the remote Python inspect script is executed against
  a local Django fixture, and the UI flow is exercised with the injected backend harness.
  Live verification on a real Ubuntu host remains for the owner (or a follow-up live
  pass).
- `pyproject.toml` support handles PEP 621 `[project].dependencies` via `pip install .`
  and a Poetry dependency fallback; exotic build backends may still need a custom
  Before script.
- Python apps listen on `127.0.0.1` behind nginx; direct app port is not exposed publicly.
- Secrets remain in the OS keychain and server-side `.env` only; no secrets were added to
  logs, chat, SQLite or git.
