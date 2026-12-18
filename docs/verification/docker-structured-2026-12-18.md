# Docker structured page verification — 2026-12-18

Branch: `feature/docker-structured`, cut from clean `main` at `9e5e574`.

## Scope

S6 Docker page: structured manager for Containers, Apps, Images, Volumes, Networks and
System & Prune, with search/filter, detail/log/inspect viewers, confirmation dialogs,
daemon controls, install/not-installed/stopped/error states, and loading state.

## What was completed / fixed

The page was already a structured implementation; this pass verified it end to end and
fixed a real modal-stack bug:

- Opening **Logs** from an installed app's detail modal previously left the app-detail
  modal on top of the log viewer. `appLogs` now closes the app-detail modal before showing
  the log viewer, so logs are visible and closable.
- Added a dedicated Docker screenshot/walk-through mode (`DOCKER_SHOTS`) covering all six
  tabs, filters, no-match empty state, action confirmations naming the exact target and
  consequence, viewer modals, and daemon/error/not-installed states in light + dark.
- Mock Docker backend now records actions (`__lastDockerAction`) and returns realistic
  logs/inspect/prune output; harness asserts Run, Pull, install-app, app-logs, create
  network and prune actions with exact parameters.

## Verified behaviours (harness assertions)

- 6 tabs; Containers table (2 rows), filter narrows to `web-1`, no-match empty state.
- Container logs viewer shows backend output; remove container confirm names `web-1` and
  explains container is stopped/deleted with named volumes kept (cancelled in UI).
- Run container modal submits image/name/ports/env/restart; assert `action=run`,
  `image=nginx:latest`, `name=demo-web`, `ports=8080:80`, `env=APP_ENV=production`.
- Pull image modal submits and asserts `action=pull`, `image=redis:7-alpine`.
- Apps catalog renders 24 apps, installed badge for Uptime Kuma; install n8n modal
  asserts `apps-install` with `app=n8n, port=5678`; installed-app detail shows Running +
  `127.0.0.1:3001`; Logs opens the log viewer on top with `apps-logs` action.
- Images/Volumes/Networks tables render; remove-image confirm names
  `ghcr.io/acme/web:2`; remove-volume confirm names `pgdata` and warns data is deleted
  permanently; network Inspect shows backend JSON; Create network asserts
  `network-create` with `name=apps, driver=bridge`.
- System & Prune: disk-usage table + 8 prune cards; Stopped containers prune confirm and
  result viewer + `prune=containers` action; all destructive confirms cancelled where not
  needed.
- Daemon version badge opens menu (Restart Docker / Stop Docker / Remove Docker); Stop
  confirm states all running containers stop (cancelled); stopped-daemon banner + Start
  Docker state; Docker-not-installed empty state with Install Docker; error banner
  showing backend message and recovery via Refresh; daemon stopped/installed states
  remount cleanly.

## Screenshots (light + dark, 25 each)

- Wide 1440×900: `docs/screenshots/docker-structured/` (50 files)
- Narrow 960×640: `docs/screenshots/docker-structured-narrow/` (50 files)

Key files (each `-light.png` and `-dark.png`): `docker-containers`,
`docker-no-match`, `docker-logs`, `docker-remove-container-confirm`, `docker-run-modal`,
`docker-pull-modal`, `docker-apps`, `docker-app-install`, `docker-app-detail`,
`docker-app-logs`, `docker-images`, `docker-remove-image-confirm`, `docker-volumes`,
`docker-remove-volume-confirm`, `docker-networks`, `docker-network-inspect`,
`docker-network-create`, `docker-system`, `docker-prune-confirm`, `docker-prune-result`,
`docker-daemon-menu`, `docker-stop-confirm`, `docker-daemon-stopped`,
`docker-not-installed`, `docker-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Docker screenshot harness — PASS in light and dark at 1440×900 and 960×640.

## Honest limits

- No live SSH/Docker daemon was touched; the walk-through uses the injected mock backend
  (mirrors Go JSON) and the existing Go `internal/remote/docker_test.go` parser/action
  script tests. Destructive real-server commands (stop/remove/prune/uninstall) were
  exercised only through confirmation/cancel or mock actions; production safety remains
  enforced by the confirmation dialogs and backend permission checks.
