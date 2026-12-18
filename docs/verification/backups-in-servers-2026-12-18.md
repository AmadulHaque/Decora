# Backups inside Servers + Domains removal — 2026-12-18

Branch: `feature/server-backups-destinations` → merged to `main`

## Owner correction implemented

1. Domains service removed from app surfaces:
   - service selector (`SERVICE_META` / `ServiceId`), sidebar/new-tab entries, Home card/section, Settings → Services toggle, App tab routes/render, and Home queries.
   - Backend app wiring, schedulers, service-defaults and domain API bindings removed; persisted `enabled_services` is normalized on startup.
   - Existing `0012_domains` schema/data and the inert `internal/domains` package remain for data safety; nothing in the app exposes or runs them.
2. Backups moved inside each connected server:
   - New `Backups` section in `ServerTab` (visible for server connections, not local terminal).
   - Lists only that server's jobs, history, restores, missed/overdue warnings.
   - New backup job is locked to the current server; database list is filtered to that server; files choose a server folder.
   - Destinations: **Same server folder**, **Local download**, **S3**, **Google Drive**.
   - S3: owner enters endpoint, region, bucket, prefix, access key ID, secret access key.
   - Google Drive: owner enters folder ID and service-account JSON (API config).
   - Backup list/history show download, restore, delete, schedule, run now, retention cleanup, and destination location.
   - Standalone Backups service/tab/card removed; duplicate Settings → Backups section removed; Settings → Backup (local snapshots) remains.
3. Secrets:
   - S3 access key ID + secret access key and Google service-account JSON are stored only in the OS keychain (`decora.backups.destinations`, accounts `job:<id>:*`).
   - No credential columns in `backup_jobs` / `backup_runs` / `backup_restores`; credentials never returned in job JSON and never logged.
   - Tests assert credential-like columns are absent and secret values never appear in SQLite.
4. Design:
   - Embedded Backups uses the compact service subbar (Jobs / History) and hides the standalone hero; neutral existing Decora styling; light + dark verified.

## Schema

- `0014_backup_destinations.sql`: destination columns on `backup_jobs` (`destination`, S3 non-secret config, Drive folder ID, access-configured flags) and run columns (`destination`, `destination_detail`, `file_name`). No secret values stored in SQLite.

## Backend behaviour

- Backup run:
  - server folder: existing on-server move;
  - local download: existing local file;
  - S3: temp local copy → SigV4 PUT to S3-compatible endpoint, detail `s3://bucket/key`;
  - Google Drive: service-account JWT → Drive resumable/multipart upload into folder, detail web view link or `gdrive://id`.
- Download/test/restore of S3/Google Drive runs pulls the object from the cloud destination to a temp/local file, verifies SHA-256, then proceeds.
- Delete and retention remove the cloud object (S3 DELETE / Drive files.delete) as well as local/server copies.

## Gates

- `gofmt -l .` — clean
- `go vet ./...` — clean
- `go test ./...` — all packages pass
- `frontend`: `npx tsc --noEmit` — pass
- `frontend`: `npm test -- --run` — 10 files, 46 tests pass
- `frontend`: `npm run build` — pass
- `make build` (personal) — pass
- `make build-public` — pass

Focused tests added:
- `TestS3UploadDownloadDeleteWithKeychainCredentials`
- `TestGoogleDriveUploadDownloadDeleteWithKeychainCredentials`
- `TestBackupDestinationsStoreSecretsOnlyInKeychain`
- `services.test.ts` removed-service normalization; `backups.test.ts` destination labels.

## UI evidence (injected backend harness, light + dark)

Directory: `docs/screenshots/backups-in-server-2026-12-18/` (34 images)

Key captures:
- `home-no-domains-backups-{light,dark}.png` — Domains + standalone Backups cards gone from Home.
- `settings-services-no-domains-backups-{light,dark}.png` — no Domains/Backups service toggles; no duplicate Backups nav entry; Backup nav remains.
- `backups-list-{light,dark}.png` — in-server Backups with all four destinations (server folder, local download, S3, Google Drive), alerts, jobs.
- `backups-running-{light,dark}.png` — progress near Run now.
- `backups-job-form-{light,dark}.png`, `backups-job-form-s3-{light,dark}.png`, `backups-job-form-drive-{light,dark}.png`, `backups-job-form-source-{light,dark}.png` — destination selector, S3 credential fields, Google Drive config fields, source check.
- `backups-history-{light,dark}.png`, `backups-history-failed-{light,dark}.png`, `backups-history-expanded-{light,dark}.png` — download/restore/delete/detail actions.
- `backups-restore-confirm-{light,dark}.png`, `backups-restore-running-{light,dark}.png`, `backups-restore-result-{light,dark}.png`, `backups-restores-{light,dark}.png`.
- `backups-retention-{light,dark}.png`, `backups-empty-{light,dark}.png`.

Harness assertions passed: no horizontal overflow on Home, Settings, Backups jobs, history table or cards; destination labels present; embedded hero hidden; locked server field; S3/Google Drive config fields present; empty/error/restore/retention flows exercised.

## Honest limits

- S3/Google Drive upload/download/delete are verified against local `httptest` fakes and unit tests, not live AWS/R2/Drive accounts.
- UI evidence is from the production frontend build driven with the injected in-memory backend (standard Decora harness); no production server or real cloud bucket was touched. Backup destructive actions were never run against a live host.
