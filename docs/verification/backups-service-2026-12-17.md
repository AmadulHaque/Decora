# Backups service verification — 2026-12-17

Branch: `feature/backups-service`, cut from clean `main` at `a9192f6` (after Domains was merged
and pushed). Owner order 2026-12-17: build Domains first, then Backups; merge to `main` and
push when green.

Phase commits:

- `59debd7` — Add Backups data model and job definitions service (migration `0013_backups.sql`,
  job CRUD/validation/list/summary/overdue/next-due, tests).
- `d9bf92b` — Add Backups run, download and verification pipeline (SSH/SFTP streaming transport
  extensions, engine command planners, per-server run queue, progress events, checksum and
  test-open verification, disk-space pre-check, cancel cleanup, tests).
- `871c815` — Add Backups scheduler, missed-schedule catch-up and alerts (minute ticker,
  ask-first missed detection, idempotent schedule slot, Run all due, OS notifications,
  overdue alerts, tests).
- `2d33647` — Add Backups retention preview, cleanup and auto-pruning (Daystack-only file
  selection, keep last N / keep D days union, per-file failure reporting, tests).
- `40def6b` — Add Backups restore, download, delete and source checks (typed production
  confirmation, safety backup, restore verification, restore history, remote-only download,
  delete confirmation re-check, source discovery, tests).
- `0e3cc5a` — Add Backups frontend service and screens (service selector/Home card + section,
  jobs list, job form, history + restores, restore dialog, retention dialog, Settings →
  Backups, CSS tokens only, frontend unit tests).
- Evidence commit adds `frontend/scripts/screenshots.mjs` Backups mock + capture, light/dark
  screenshots, this report, and the failed-run file-label polish.

## Settled defaults applied (no open decisions)

- PostgreSQL uses **`pg_dump -Fc`** custom format (restored with `pg_restore`).
- Default storage target is **Both** — this computer's local backup folder (default under
  the app data `backups/` folder, configurable in Settings → Backups) **and** an on-server
  folder (default `/var/backups/decora`).
- **Missed schedules ask first and never auto-run.** Slots before launch appear in the
  missed banner with a one-click "Run now"; the in-app minute ticker only auto-runs slots
  reached while the app is running.
- Backups is present in **both** public and personal builds. Existing installs get Backups
  enabled once (`backups_service_introduced` setting); after that the Settings → Services
  toggle is respected. Fresh defaults: public `servers, databases, domains, backups, notes`;
  personal `finance, domains, backups`.
- Built after Domains was merged to `main` + pushed; no parallel edits with Domains.
- Engine coverage: MySQL, PostgreSQL, MongoDB, Redis backup/restore planners are implemented
  and flag-tested; PostgreSQL and MySQL are the main tested run/restore paths.

## Data model (additive migration `0013_backups.sql`)

- `backup_jobs`: id, name, type (database/files), server_id FK → servers (cascade),
  database_ref JSON metadata (engine/database/host/port/username/databaseId, no password),
  source_path, **exclude_patterns** (added for file excludes), schedule_kind/time/weekday,
  target_local_dir, target_remote_dir, keep_last_n, keep_days, compression, enabled,
  timestamps. Index `(enabled, schedule_kind)`.
- `backup_runs`: id, job_id nullable FK → backup_jobs (so safety backups can be job-less),
  server_id FK → servers, trigger_kind (manual/scheduled/missed-catchup/restore-safety),
  status, scheduled_for, started/finished/duration, size_bytes, checksum_sha256, local_path,
  remote_path, error_message/error_detail, verified, created_by_app, pruned_at, prune_error,
  deleted_at. Indexes on (job_id, started_at), (server_id, started_at), status; unique index
  `(job_id, scheduled_for)` guards one scheduled slot (NULL slots do not conflict).
- `backup_restores`: id, run_id FK, target_server_id FK SET NULL, target_database,
  target_engine, safety_backup_run_id FK SET NULL, status, started/finished,
  error_message/error_detail, message, verified.
- No credential columns anywhere in backup tables.

## Credential safety

- Backups stores no secrets. DB connection credentials come from the existing Databases
  service credential accessor at run time and are never written to backup tables, logs,
  filenames or metadata.
- Dump/restore passwords are uploaded to the server as `0600` env/config files over SFTP
  (`PGPASSWORD`, `MYSQL_PWD`, `REDISCLI_AUTH`, Mongo config file) and the remote temp folder
  is removed in the same session. Scripts source the env file rather than putting the
  password on the command line, so it does not appear in the remote process list.
- Tests assert the password never appears in recorded command text, secret files use mode
  `0600`, and backup tables contain no password/secret/credential columns. Raw error details
  are scrubbed of the password before storage.
- Note: the existing Databases service was left untouched; Backups adds no new credential
  storage and no plaintext secrets to its own schema/logs/filenames.

## Behaviour implemented

- **Jobs:** create/edit/enable/disable; type database/files; server from existing Servers;
  saved database dropdown from Databases or manual engine/database/host/port/user; file
  source path + excludes; schedule manual/daily/weekly + time + weekday; storage
  local/remote/both with folder picker; keep last N / keep days; compression; enabled.
  Check source tests folder+tar or dump tool + live connection before saving.
- **Execution:** queued background run; one backup at a time per server, up to 3 other
  servers concurrently; progress events on/near the Run button; cancel stops the remote
  command (SSH SIGTERM + session close), removes temp files and never presents a partial
  file as success. Remote dump into `/tmp/decora-backup-<run>`, 128KB SFTP streaming
  download with progress, size + SHA-256 verification (remote `sha256sum`/`shasum` and local
  hash compared when both copies exist), local disk-space pre-check, "test open" verification
  (tar list / `PGDMP` / MySQL dump header / gzip Mongo archive / `REDIS` header), atomic
  rename/move into place, never overwriting an existing file. Unique timestamped names with
  no credentials. Errors use plain wording plus expandable raw detail.
- **Scheduler/alerts:** in-app minute ticker; idempotent slot guard; missed slots before
  launch offered via banner and `Run all due`, never auto-run; failure OS/in-app alert for
  scheduled/catch-up runs; overdue warning daily 48h / weekly 8 days, notification once per
  job per day; Home launcher/card shows last successful backup relative time and warning.
- **History:** paginated filtered query by job/server/status/date range/search; expandable
  row with duration, size, checksum, verified, local/server paths (copy path), trigger,
  error plain + raw details, prune state; actions Download (from on-server copy with
  progress/progress events, unique local name so existing files are never overwritten),
  Open folder, Test open, Restore (successful verified only), Delete (in-app confirm naming
  the file; Go re-checks confirm and removes both copies, marks history deleted). Restores
  tab records every restore, target, engine, verification, safety backup and errors.
- **Retention:** after a successful run auto-prunes surplus Daystack-created successful
  runs for that job (accounts for the just-created run) using union of keep-last-N and
  keep-days; only paths recorded on those runs are deleted, never foreign files; delete
  failures are stored in `prune_error` and reported. Manual "Clean now" previews the exact
  list and requires explicit confirmation; Go rejects empty or stale/non-surplus lists.
- **Restore:** choose verified successful backup → target server + database connection /
  database name + engine → safety backup toggle (default on) → production target marking /
  automatic production-looking server or database name → typed database-name confirmation
  (wrong/missing name blocked in Go; UI disables start) → background restore with progress
  and clear "Do not close Decora" state → restore runs through 0600 uploaded source and
  secret env files → verification query (table count for PG/MySQL, `mongosh` stats,
  Redis `PING`) → restore record/result. Safety backup is taken first, recorded as a
  `restore-safety` run linked from the restore, and shown in history. Redis restore places
  the RDB and never restarts Redis silently; the result message tells the owner to restart
  manually.
- **UI:** calm hero + stats, missed banner with Run now, overdue/failed banner, job cards
  with schedule/last run/storage/retention and Run now/Cancel/History/Clean now/Edit/toggle,
  job form with Check source result, history filters/tabs/expandable rows, restore dialog
  and result, retention preview/clean dialog, Home card + section, Settings → Backups
  (default local folder picker, failure/overdue notification toggle, missed schedules
  "Ask first"), empty state; English only, light + dark, in-app confirm modals (no
  `window.confirm`/`window.alert`).

## Acceptance checks mapped to tests

- Job CRUD/defaults/validation/database refs/no credential columns/server cascade/overdue/
  next due: `internal/backups/backups_test.go`.
- MySQL + PostgreSQL Run now (dump downloaded/remote stored, size/checksum/verified/history,
  dump headers), file tar.gz excludes, failure plain error + isolation, cancel mid-download
  temp cleanup, disk-space error: `internal/backups/run_test.go`.
- Exact engine flags (MySQL `--single-transaction --routines --triggers`, PG `-Fc`,
  `mongodump --archive --gzip`, Redis `--rdb`, tar `-czf/-cf`), restore counterparts, no
  password on command lines, Redis never restarts:
  `internal/backups/commands_internal_test.go`.
- Daily schedule fires at set time; missed schedule ask-first + Run all due catch-up; slot
  never duplicated (repeat tick, restart-style tick while running, unique index); weekly
  weekday; scheduled failure isolation + one OS notification; overdue notification once per
  day: `internal/backups/scheduler_test.go`.
- Keep-last-3 run 5 times removes exactly 2 oldest Daystack files, foreign file untouched;
  manual preview + confirm + rejects stale/non-surplus; keep-days; remote delete failure
  reported not hidden: `internal/backups/retention_test.go`.
- Restore production typed confirmation (missing/wrong blocked), safety backup taken first
  and linked/recorded, restore verification + history, throwaway target, failed source
  rejected; remote-only download with unique local name (no overwrite); delete confirm +
  file removal + history mark; source checks:
  `internal/backups/restore_test.go`.
- History 10,000 seeded rows (filters/search/pagination/server) and 100 jobs list:
  `internal/backups/scale_test.go`.
- Frontend helper tests (schedule/source/storage/retention/status/size/duration/relative
  time/production heuristic/progress): `frontend/src/lib/backups.test.ts`; service registry:
  `frontend/src/lib/services.test.ts`; settings migration: `app_test.go`.

## Gate results (all green)

- `go test ./...` — PASS (all packages, including `internal/backups`, `internal/remote`).
- `gofmt -l .` and `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS; `build/bin/Decora.app` rebuilt.
- Screenshot harness (`BACKUPS_SHOTS=1`) — PASS with assertions at 1440×900 and 960×640:
  Home warning, 4 job cards, missed + overdue/failed banners, no horizontal overflow on
  page/list-head/job-cards, Run now running state with progress + cancel, job form +
  Check source result, history table + failed row error details + expanded success row
  Test open, restore typed confirmation disabled until name typed + running/do-not-close +
  result, restore history row, retention preview exact one file, Settings Backups section,
  empty state.

## Screenshots

Light + dark, 15 states × 2 themes = 30 files per directory.

- Wide 1440×900: `docs/screenshots/backups/`
  - `home-backups-{light,dark}.png`
  - `backups-list-{light,dark}.png`
  - `backups-running-{light,dark}.png`
  - `backups-job-form-{light,dark}.png` and `backups-job-form-source-{light,dark}.png`
  - `backups-history-{light,dark}.png`
  - `backups-history-failed-{light,dark}.png`
  - `backups-history-expanded-{light,dark}.png`
  - `backups-restore-confirm-{light,dark}.png`
  - `backups-restore-running-{light,dark}.png`
  - `backups-restore-result-{light,dark}.png`
  - `backups-restores-{light,dark}.png`
  - `backups-retention-{light,dark}.png`
  - `settings-backups-{light,dark}.png`
  - `backups-empty-{light,dark}.png`
- Narrow 960×640: `docs/screenshots/backups-narrow/` (same 15 states × 2 themes).

## Honest limits / owner checks

- Automated tests use a fake transport and fake notifier; no live server or real database was
  touched during gates. Real SSH dump/download/restore, Mongo config-file auth and Redis RDB
  placement should be verified on throwaway targets by the owner before relying on them.
  Destructive tests ran only against fake/in-memory data.
- OS notification delivery for scheduled failures/overdue is exercised through a fake
  notifier; real macOS permission/banner was not triggered in the gate.
- Screenshots use the frontend screenshot harness with an injected backend mirroring Go JSON
  shapes (same approach as Domains/Deploy/Web Server evidence). `make build` compiled the
  desktop app, but the signed-off GUI flow was not manually clicked on the owner's desktop.
- Engine notes: PostgreSQL custom `-Fc` restore uses `pg_restore --clean --if-exists
  --no-owner` (destructive by design after confirmation). MySQL restore uses `mysql`; restore
  verification counts `information_schema.tables`. MongoDB password uses a `0600` config
  file and `mongorestore --archive --gzip`; verify against a live MongoDB version. Redis
  restore only places the RDB (or `/tmp/redis-dump.rdb` if `/var/lib/redis` is missing) and
  never restarts the service.
- Not built (out of MVP, per brief): cloud targets (S3/Google Drive), incremental or
  differential file backups, backup encryption/passphrase, background daemon schedules while
  the app is closed, point-in-time binlog/WAL restore, and a server-path browser wired into
  the job form (path is typed; the Files page already exists for browsing separately).
- Backups has no UI delete-job control (jobs can be edited/paused); the backend `DeleteJob`
  exists for future cleanup.
- File job compression toggle controls `.tar.gz` vs `.tar`; database engine formats follow
  the engine (`pg_dump -Fc`, `mongodump --gzip`, MySQL plain dump, Redis RDB) so restore
  stays reliable.
