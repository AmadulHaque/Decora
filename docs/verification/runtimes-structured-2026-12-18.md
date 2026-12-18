# Runtimes structured page verification — 2026-12-18

Branch: `feature/runtimes-structured`, cut from clean `main` at `e097260`.

## Scope

S9 Runtimes page: structured tabs for Node.js, Bun, Go and PHP; installed-version list
with source/path and Default chip; managed version actions (Set default, Uninstall with
confirmation); install controls per runtime; nvm installer; loading, empty, error states.

## What was completed / fixed

- Added a dedicated no-data error state (`Could not read runtimes` + backend message +
  **Try again**) instead of rendering an empty shell when status cannot be loaded.
- Labelled the Bun user selector **Install for** so it is clear which user gets Bunny,
  matching the existing nvm selector.
- Added dedicated `RUNTIMES_SHOTS` walk-through with recorded mock actions; mock status
  now includes managed Node versions (24.12.0 non-default, 22.21.0 default, 20.18.0 nvm)
  so Default/Set default/Uninstall controls are genuinely exercised.

## Verified behaviours (harness assertions)

- 4 runtime tabs; Node tab renders 3 installed versions (managed ×2 + nvm).
- Set default on 24.12.0 asserts `SetRuntimeDefault(node, 24.12.0)`.
- Uninstall confirm title `Uninstall Node.js 24.12.0`, message says other versions are not
  touched, confirm button `Uninstall version` (cancelled in UI).
- Node install selects 26.15.0 and asserts `install(node, 26.15.0, user=root)`.
- nvm selects `deploy` and asserts `InstallNvm(user=deploy)`.
- Bun tab shows 1.1.30, `Install for` selector + Install Bun asserts
  `install(bun, user=deploy)`.
- Go tab shows 1.24.0 + Install Go asserts `install(go)`; PHP tab shows 8.3.6 + Install PHP
  asserts `install(php)`.
- Empty state after status has no versions shows `No Node.js version installed yet`.
- Reload with failing status shows the structured error card + `Try again`; clearing the
  failure and clicking `Try again` loads the versions again.

## Screenshots (light + dark, 7 each)

- Wide 1440×900: `docs/screenshots/runtimes-structured/` (14 files)
- Narrow 960×640: `docs/screenshots/runtimes-structured-narrow/` (14 files)

Files (each `-light.png` and `-dark.png`): `runtimes-node`,
`runtimes-uninstall-confirm`, `runtimes-bun`, `runtimes-go`, `runtimes-php`,
`runtimes-empty`, `runtimes-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Runtimes screenshot harness — PASS light + dark at 1440×900 and 960×640.

## Honest limits

- Verification uses the injected mock backend (mirrors Go JSON) plus existing Go
  `internal/remote/runtimes.go` tests/scripts; no real server installs/uninstalls were
  run. Destructive uninstall was confirmation-tested and cancelled in the UI.
