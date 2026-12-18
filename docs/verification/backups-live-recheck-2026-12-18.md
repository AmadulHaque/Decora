# Backups-in-Servers live recheck — 2026-12-18

Commit base: `3ac6d38` (main after release evidence merge)

## Native app smoke (actual built app)

- Launched `build/bin/Decora.app/Contents/MacOS/Decora` with `DECORA_DATA_DIR=<temp>` so no user data was touched.
- Process stayed running, native window `Decora` opened (1280×800, position 80/48), and shutdown was clean.
- Fresh live SQLite DB showed:
  - migrations = 14 (`0014_backup_destinations.sql` applied);
  - `enabled_services = ["servers","databases","notes"]` for the current public build (no Domains or Backups service enabled by default);
  - tables `backup_jobs`, `backup_runs`, `backup_restores` present;
  - `backups_local_dir` defaulted to the isolated data folder.

## Injected-backend UI harness checks (production frontend build, light + dark)

Phase directory: `docs/screenshots/backups-live-recheck-2026-12-18/` (38 images)

Verified:
- Home has **no Domains card** and **no standalone Backups card**.
- Settings → Services has **no Domains or Backups toggle**; Settings nav has **no duplicate Backups entry** and still has the local **Backup** entry.
- Connected **Staging** server opens Backups and shows only its own job (`Staging DB dump`); Production jobs are not visible there.
- Connected **Production VPS** server opens Backups and shows its four jobs covering:
  - Same server folder
  - Local download
  - S3 (`S3 · decora-backups/production`)
  - Google Drive
- New backup job is locked to the current server, exposes all four destination choices, shows S3 endpoint/region/bucket/prefix + credential fields and Google Drive folder ID + service-account JSON fields.
- Run-now progress appears near the button; source check passes.
- History shows failed detail, expanded success detail, **cloud-backed run destination (`s3://...`) and Download action** (toast confirms download).
- Restore confirmation/progress/result, restores tab, retention cleanup preview, and empty state all render correctly.
- No horizontal overflow assertions triggered; no console errors reported.

## Evidence files

- `docs/screenshots/backups-live-recheck-2026-12-18/backups-list-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/backups-staging-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/backups-history-cloud-download-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/backups-job-form-s3-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/backups-job-form-drive-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/settings-services-no-domains-backups-{light,dark}.png`
- `docs/screenshots/backups-live-recheck-2026-12-18/home-no-domains-backups-{light,dark}.png`

## Honest limits

- S3/Google Drive network operations were verified with local `httptest` fakes; no live cloud account or production SSH server was touched.
- Staging/Production server flows use the injected in-memory backend; the native smoke launch verified the real app binary boots and migrates a fresh live SQLite database.
