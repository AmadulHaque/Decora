# Deploy final-test verification — 2026-12-18

Branch: `feature/deploy-final-test`, cut from clean `main` at `9bdab4e` (Domains and
Backups confirmed merged).

## Scope

Final test of the Deploy feature across all **8 stages** in light and dark, plus targeted
compactness/clutter fixes found during the walk-through:

1. Source — GitHub repository / Local zip
2. Stack — 12 stack tiles
3. Services — suggested services, DB config, Test connection, create confirmation
4. Folder — Managed / Simple deployment type + folder path/name
5. Scripts — before/after scripts, environment, timeout
6. Checks — health check URL, keep releases, failure alert toggle
7. GitHub — Deploy on push / Deploy on tag / Manual only templates + YAML peek
8. Review — summary with Edit jumps + Deployment button
9. Post-deploy — Running/log, Failure, Success + rollback, Home after deploy

## Fixes / polish made

- `dep-stage-card` fixed minimum height reduced `340px → 240px`. Stage 6 (Checks) and
  other light stages no longer have a large empty card underneath the controls; the
  stage footer sits closer to the content. No other layout or behaviour changed.
- Deploy service tile remove control is now a small 22px round ghost button instead of a
  full-height bordered column, reducing visual clutter between service tiles.
- Screenshot harness: clears the zip-scan toast before the Stage 1 zip evidence shot and
  asserts all 8 stage progress steps render. Deploy capture passes at 1440×900 and
  960×640 with no console errors.

No backend/deploy engine behaviour was changed; existing deploy unit tests remain green.

## Stage walk evidence

Harness drive (`DEPLOY_SHOTS=1`) completed every stage without error:

- Stage 1 GitHub: repo `AmadulHaque/decora-shop`, Read repository, detected Laravel,
  project name `laravel-shop`; Stage 1 zip variant scanned `laravel-shop.zip` (128 files,
  detected Laravel) with Rescan/Change zip.
- Stage 2 Stack: all stack tiles render, detected Laravel selected.
- Stage 3 Services: suggested services toggle, Database expands with Engine/Database
  name/Setup/Test connection (ready), Create new shows explicit confirm warning and
  blocks Next until confirmed, "Use existing" returns ready.
- Stage 4 Folder: Managed (Recommended) / Simple switch, path preview updates between
  `/var/www/laravel-shop/current` and `/var/www/laravel-shop`.
- Stage 5 Scripts: before/after editors, suggested scripts fill both, Environment and
  Timeout fields render.
- Stage 6 Checks: Health check URL input, Keep releases stepper, failure notification
  checkbox; compact card.
- Stage 7 GitHub: three template modes, Deploy on push selected, View template opens YAML
  peek with Copy workflow / Download deploy.yml / Copy deploy.sh / Download deploy.sh.
- Stage 8 Review: summary rows (Project, Source, Stack, Services, Deploy type, Folder,
  Scripts, Health check, Releases kept, GitHub Actions) with Edit actions and exactly one
  Deployment button.
- Running → log open/close, Failure banner + Try again/Go back, Success banner +
  Open site/Rollback/Done, Home after deploy, zip Stage 1, fast lane Skip to Deployment,
  empty state, project page/history/rollback confirm/settings.

## Gate results (all green)

- `go test ./...` — PASS (all packages).
- `gofmt -l .` and `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS; `build/bin/Decora.app` rebuilt.
- Deploy screenshot harness — PASS at 1440×900 and 960×640.

## Screenshots (light + dark, 46 files per directory)

- Wide 1440×900: `docs/screenshots/deploy-final-test/`
- Narrow 960×640: `docs/screenshots/deploy-final-test-narrow/`

Both contain every Deploy screen/stage, including:

- `deploy-home-{light,dark}.png`, `deploy-home-after-{light,dark}.png`,
  `deploy-empty-{light,dark}.png`, `deploy-project-{light,dark}.png`
- `deploy-history-{light,dark}.png`, `deploy-rollback-confirm-{light,dark}.png`,
  `deploy-settings-{light,dark}.png`
- `deploy-stage1-github-{light,dark}.png`, `deploy-stage1-zip-{light,dark}.png`
- `deploy-stage2-stack-{light,dark}.png`
- `deploy-stage3-services-{light,dark}.png`,
  `deploy-stage3-create-confirm-{light,dark}.png`
- `deploy-stage4-folder-{light,dark}.png`, `deploy-stage4-simple-{light,dark}.png`
- `deploy-stage5-scripts-{light,dark}.png`
- `deploy-stage6-checks-{light,dark}.png`
- `deploy-stage7-templates-{light,dark}.png`
- `deploy-final-review-{light,dark}.png`, `deploy-fast-lane-{light,dark}.png`
- `deploy-running-{light,dark}.png`, `deploy-running-log-{light,dark}.png`
- `deploy-failure-{light,dark}.png`, `deploy-success-{light,dark}.png`

## Honest limits

- No live SSH server or real GitHub repository was used in this environment; the full
  stage walk uses the injected-backend screenshot harness (mirroring Go JSON shapes) and
  backend deploy tests cover plans, scripts, lock/attach, interrupted recovery, templates
  and rollback. A real deploy against a throwaway server/repo should still be verified by
  the owner before relying on it in production.
