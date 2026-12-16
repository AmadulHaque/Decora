# Deploy smooth redesign verification — 2026-12-17

Branch: `feature/deploy-smooth` (created from updated `main` after the Decora rename merge).
Merge rule: push + PR only; owner reviews/approves before merge.

## Audit and design decisions

See `docs/verification/deploy-smooth-audit-2026-12-17.md` for the engine audit, reused
pieces, added pieces and open owner decisions. Summary of defaults used from the brief:

- Managed release mode default; Simple available in Stage 4 / Settings.
- Manual-only GitHub template default; Push and Tag templates available; auto-deploy toggle
  stored off by default.
- Failure alert toggle default on; delivery currently in-app (failure screen + toast). OS
  notification channel remains owner decision §9.3.
- Services MVP: Database (MySQL/PostgreSQL/MongoDB/SQLite), Redis, shared-folder Storage,
  Nginx, queue worker + scheduler where the stack needs them. Later: S3, Apache/Caddy, SSL.
- Fast lane: Stage 2 onward **Skip to Deployment →** jumps to Review with defaults; verified
  in the screenshot harness (`deploy-fast-lane-*`); full stage walk also works.

## Gate results

- `go test ./...` — PASS (all packages, including new deploy tests).
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (8 files, 36 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS; `build/bin/Decora.app` rebuilt.
- Frontend bundle grep for Daystack/AmarHisab — CLEAN.
- Migration 0011 (`deploy_projects`, deployment progress columns) applied on fresh store;
  store migration tests updated to 11 migrations and pass. Existing deployment records load
  with defaults via `scanSmoothDeployment`.

## New Deploy backend tests (all PASS)

- `TestDeployProjectSaveGetListHistoryAndDelete` — project save/normalize, get, update,
  list with last deployment, DeployHome, paginated history with steps/source detail, delete.
- `TestDeployProjectValidationRequiresServiceConfirm` — explicit confirmation required for
  `create` services; unconfirmed create is rejected; missing repository fails.
- `TestDeployStepPlanOrderingAndOmissions` — simple zip steps omit managed-only steps and
  scripts/health; full managed plan is services → code → prepare → before → build → after →
  health → switch; health before switch.
- `TestManagedHealthCheckGateRunsBeforeSymlinkSwitch` — generated managed zip script runs
  the health gate before the `current` symlink move.
- `TestDeployLockAttachesToRunningJob` — second deploy attempt attaches to the running job
  with `alreadyRunning` and plain message.
- `TestRecoverInterruptedDeployments` — running deployment marked `interrupted` with plain
  Retry message on startup recovery.
- `TestTemplateTriggerVariants` — push / tag / manual template YAML variants and invalid
  trigger validation.
- `TestServiceCatalogAndScriptSuggestions` — service catalog includes all MVP services;
  Laravel script suggestion; log secret scrubbing removes known secrets.
- Existing deploy zip/template/rollback/keychain tests remain green (managed health failure
  test now asserts the pre-switch gate leaves the old release live).

## Screenshots (light + dark, 46 files)

Directory: `docs/screenshots/deploy-smooth/`

Every screen and stage in the brief (each `-light.png` and `-dark.png`):

- `deploy-home` (project cards with Success/Failed/Never deployed + Redeploy)
- `deploy-empty` (empty state: "Deploy your first project" + New deployment)
- `deploy-project` (project page: last deploy, recent deployments)
- `deploy-history` and `deploy-rollback-confirm`
- `deploy-settings` (Basics, Release, Services, Scripts, Checks, GitHub, Danger zone)
- `deploy-stage1-github` and `deploy-stage1-zip` (source choice, repo scan/detected stack,
  zip scan/detected stack; skipped GitHub progress item shown for zip)
- `deploy-stage2-stack` (brand-icon stack tiles, detected Laravel selected)
- `deploy-stage3-services` (suggested services, one tile expanded with Test connection +
  ready status) and `deploy-stage3-create-confirm` (explicit confirm before creation)
- `deploy-stage4-folder` and `deploy-stage4-simple`
- `deploy-stage5-scripts` (Before/After editors with line numbers + Use suggested)
- `deploy-stage6-checks` (health URL, keep releases 5 stepper, alert toggle)
- `deploy-stage7-templates` (template cards + YAML peek + copy/download buttons)
- `deploy-final-review` (summary with Edit jumps + **Deployment** button)
- `deploy-fast-lane` (Skip to Deployment → Review)
- `deploy-running` and `deploy-running-log` (step list with done/running/waiting + elapsed
  times; Show/Hide log, Copy, live log indicator)
- `deploy-failure` (failed step red, plain reason, Try again + Go back to last version)
- `deploy-success` (Deployed, total time, commit detail, Open site, Rollback, Done)
- `deploy-home-after`

## Honest limits / live checks still needed

This environment had no reachable SSH server / live GitHub repo for end-to-end network
deploys. Unit tests + the injected-backend UI harness cover the flows, validation, plans,
scripts, lock/attach, interrupted recovery, history and screenshots. Real SSH deploy,
private-repo clone, service creation on a live server, and OS notifications should be
verified by the owner on the connected server before merge.
