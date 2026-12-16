# Deploy smooth redesign — engine audit (2026-12-17)

Branch: `feature/deploy-smooth` (from updated `main` after the Decora rename merge).

## Existing engine audit (reused where sound)

The merged `feature/deploy` engine on `main` already provided:

- Local zip validation/scanning (`zip.go`): traversal/symlink/size limits, stack detection,
  archive root and suggested folder. **Reused** unchanged for zip Stage 1.
- Zip deploy scripts (`zip_deploy.go`, `scripts.go`): simple/managed body, shared storage,
  atomic `replace_symlink`, deploy lock (`flock`/dir lock), 5-minute script timeout, health
  check helper, `set -e` failure cleanup. **Reused** and tightened: managed health check now
  runs **before** the live symlink switch, so a failed health check never moves `current`.
- Stack build commands (`templates.go` `stackTemplateCommands`), template workflow/deploy.sh
  generation. **Reused** for the new job "Building" step and script suggestions; templates
  gained `Trigger` support (`push`/`tag`/`manual`) while keeping the existing default.
- GitHub integration (`github.go`): token in OS keychain (`decora.deploy`, migrated from
  `daystack.deploy`), deploy key generation, add key via API, `TestGitHubConnection`.
  **Reused**; added `ScanRepository` for default branch/private flag/stack detection via the
  GitHub API.
- Rollback (`rollback.go`, `DeployRollback`): lock, atomic symlink switch, health restore.
  **Reused**; rollback now records a `rolled_back` history row and updates the active release.
- Persistence `deployments` / `deploy_releases` (migration 0010). **Kept**; migration 0011
  adds project columns (`project_id`, `steps_json`, `duration_ms`, `source_detail`,
  `trigger_kind`, `site_url`) and the `deploy_projects` table. Existing records get safe
  defaults and continue to load.
- Old `DeployStatus`/`DeployZip` bindings remain for compatibility/tests; the old UI was
  replaced.

## What was added / reshaped

- `internal/deploy/projects.go`: project validation/persistence/CRUD, home data, task-local
  history pagination, stack script suggestions.
- `internal/deploy/services.go`: service catalog, stack service configs, detection/Test
  connection statuses (ready / needs setup / missing), explicit create confirmation, safe
  database/Redis/storage/Nginx/queue/scheduler setup, keychain-only secrets + shared `.env`,
  log secret scrubbing.
- `internal/deploy/jobs.go` + `steps.go`: async queued deploy jobs per project, one active
  deploy lock per project with attach responses, per-step plan that omits inapplicable steps,
  live step state + log via Wails event stream (`deploy:progress`, emitted from Go; the
  desktop equivalent of SSE), elapsed/final durations, interrupted-job recovery on launch,
  release history records, retry/rollback support.
- `internal/remote/stream.go`: SSH `RunStream` line streaming for live logs.
- Frontend replacement (`ServerDeploy.tsx` + `deploy/deployMeta.ts` +
  `deploy/brandIcons.tsx`): Deploy home, project page, History, Settings, and the 8-stage
  flow (Source → Stack → Services → Folder → Scripts → Checks → GitHub Actions → Review) with
  stage chrome, progress indicator, Back/Next value retention, validation on the stage,
  Skip to Deployment fast lane, and the **Deployment** button.
- Brand icons: bundled locally from Simple Icons (CC0-1.0; see
  `frontend/src/assets/brand-icons/README.md`), plus a small custom scheduler clock; no
  hotlinked icons. Icons are monochrome paths coloured per brand for light/dark themes.

## Decisions / notes for owner review

- Defaults follow the brief recommendations: Managed release mode; Manual-only GitHub
  template; auto-deploy off per project; failure alert on.
- Failure notification channel: currently an in-app toast + failure screen. OS notification
  channel is still an owner decision (§9.3); no external notification service is used.
- Services MVP implemented: Database (MySQL/PostgreSQL/MongoDB/SQLite), Redis, shared-folder
  Storage, Nginx, queue worker + scheduler where the stack needs them. S3-compatible
  storage, Apache/Caddy and SSL remain later owner decisions.
- GitHub auto-deploy: the provided workflow template deploys on the selected trigger
  (push/tag); the per-project toggle is stored and editable, but no Decora-side webhook is
  required.
- New-deployment `zip` values and project cards/history live fully offline in SQLite; only
  actual deploys, Test connection and repo/zip scanning need the network/server.
- Old saved deployment records remain in History-capable form; pre-existing projects without
  `project_id` still render in the legacy-compatible data path and can be migrated by saving
  a project in Settings.
