# Cron jobs structured page verification — 2026-12-18

Branch: `feature/cron-structured`, cut from clean `main` at `702ae20`.

## Scope

S10 Cron jobs page: structured User crontabs (variables + scheduled jobs + add job,
variable, raw crontab editor, log viewer, delete confirmation, user switcher) and System
cron (structured parsed rows instead of raw `<pre>`), with loading/empty/error states.

## What was completed / fixed

- **System cron is no longer raw read-only `<pre>` text.** Each system cron file renders
  as a card: path header with job count, variables as mono rows, comments as muted rows,
  and jobs as schedule + command rows with a user chip.
- Scheduled jobs are now framed in the same card style as Variables, with a header and
  job count; variables + jobs are consistently structured list sections.
- Added a dedicated no-data error state (`Could not read cron jobs` + backend message +
  **Try again**) instead of showing “No cron jobs for root” when status fails to load.
- Fixed a real CSS specificity bug: `textarea.text-input` was overriding
  `.svc-raw-input`/`.svc-console-input` min-heights, so the crontab editor rendered tiny
  (~3 lines instead of 320px) and other console textareas were also cramped. Selectors
  are now `textarea.svc-raw-input` / `textarea.svc-console-input`; raw editor is now a
  comfortable full-height crontab editor.
- Added `CRON_SHOTS` walk-through with recorded mock actions and richer mock data (3
  root jobs, 2 variables, deploy user job, 2 system files with jobs/comments/variables).

## Verified behaviours (harness assertions)

- User crontab: 2 variables + 3 jobs; Variables and Scheduled jobs cards render.
- Add job dialog names user (`Add cron job for root`), captures preset/expression/command/
  comment and asserts `AddCronJob(user=root, schedule="*/5 * * * *", command, comment)`.
- Variable dialog asserts `AddCronVariable(user=root, name=TZ, value=Asia/Dhaka)`.
- Edit raw dialog shows existing crontab; saving appended text asserts `SaveCronRaw`
  receives full raw content for root.
- Cron log dialog shows journal output (`CRON[1204]`).
- Delete confirmation names `Delete cron job`, exact schedule `0 3 * * *`, command
  `/usr/local/bin/backup.sh --full`, and `root's crontab` (cancelled).
- User switcher to `deploy` loads `/home/deploy/cleanup.sh`.
- System cron: 2 file cards, 6 parsed rows, no `<pre>` element; asserts `/etc/crontab`,
  `/etc/cron.d/decora`, schedules, commands and user chips.
- Empty state: `No cron jobs for root`; error reload state: `Could not read cron jobs` +
  `Try again` recovers to the jobs list.

## Screenshots (light + dark, 10 each)

- Wide 1440×900: `docs/screenshots/cron-structured/` (20 files)
- Narrow 960×640: `docs/screenshots/cron-structured-narrow/` (20 files)

Files (each `-light.png` and `-dark.png`): `cron-user`, `cron-add-job`, `cron-variable`,
`cron-raw`, `cron-log`, `cron-delete-confirm`, `cron-user-deploy`, `cron-system`,
`cron-empty`, `cron-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Cron screenshot harness — PASS light + dark at 1440×900 and 960×640.

## Honest limits

- Verification uses the injected mock backend (mirrors Go JSON) plus Go `internal/remote`
  cron tests/scripts; no live crontab was modified. Delete was confirmation-only/cancelled
  in the UI; add/variable/raw actions were verified against recorded mock calls.
