# Rename audit — Daystack → Decora (2026-12-17)

Scope: audit every hit for `Daystack`, `daystack`, `AmarHisab`, `amarhisab`, `hisab`
(384 hits across 87 files at start of task). Classification: **rename** (user-visible or
packaging identity), **migrate** (existing data/secrets must keep working), or
**keep legacy** (compatibility identifier that must not be moved/renamed on existing
installs).

## Decisions recorded for this task

- **App name**: Decora (D-E-C-O-R-A) on all user-visible surfaces: window title, app
  bundle, menu/About, default brand, installer/DMG, release assets, backup filenames,
  notifications, error copy, OAuth/browser copy, GitHub user-agent.
- **Bundle ID**: keep `com.amadulhaque.daystack` for now. It preserves macOS app identity,
  permissions and keychain prompts across the upgrade; the data/keychain migration works
  independently of it. Documented here and in `docs/RELEASING.md`.
- **SQLite filename**: keep `hisab.db` inside the new `Decora/data` directory. It is not
  user-visible and avoids an unnecessary DB-file rename. Old backups remain `.db` files
  and restore by replacing `hisab.db` as before.
- **GitHub repository name/URL**: not renamed in this task (owner decision pending).
  Docs retain the current `AmadulHaque/daystack` repository URL until the owner decides.
- **Logo/icon**: current default icon is unchanged (owner handles the Decora logo later).
- **Finance split**: no build-time split existed before this task. A build-time edition
  flag is added: `personal` (default, includes Finance) and `public` (excludes Finance
  from service metadata, defaults, navigation, Settings → Connection and Finance
  bindings). Both are named Decora identically and neither changes Finance availability
  in the other edition.
- **Google OAuth consent-screen name**: cosmetic owner-side step in Google Cloud Console
  (rename the OAuth consent app to Decora); existing Client ID/secret are untouched and
  the app keeps working with them.

## 1. Rename (user-visible / packaging)

| Area | Files / symbols | Action |
|---|---|---|
| Window title & data dir | `main.go` (`options.App.Title`, `Decora/data`, `DECORA_DATA_DIR`) | Rename; legacy dirs migrated below |
| Wails metadata | `wails.json` (`name`, `outputfilename`, `companyName`, `productName`) | Rename to Decora |
| macOS app bundle | `main.go`, `build/darwin/Info.plist` (template uses ProductName), `scripts/release-macos.sh` | App/DMG `Decora.app`, `Decora-<ver>-macos-universal.dmg` |
| CI/release | `.github/workflows/release.yml` artifact `Decora-macos-universal`, builds both editions | Rename + both editions |
| Default brand / UI copy | `app.go` defaults, `frontend/src/App.tsx`, `Home.tsx`, `SettingsModal.tsx`, `i18n.ts`, `brand.ts`, `RecoveryScreen.tsx`, `errorStore.ts`, `index.html` | Default `Decora`; custom brand preserved; strings Decora |
| Settings → Services / Connection / About | `SettingsModal.tsx`, `frontend/src/lib/services.ts`, `app.go` | Finance edition filtering; About shows Decora + version; connection copy Decora |
| Backup / export / deploy filenames | `app.go` (`Decora-<timestamp>.db`, `decora-deploy-key.pem`), `internal/finsync/sync.go`, `internal/deploy/templates.go` (`.github/workflows/decora-deploy.yml`), `internal/remote/deploy_transport.go`, `internal/deploy/service.go` | Rename |
| Google Sheets / OAuth copy | `internal/finsync/{types.go,oauth.go,sync.go}` (`Decora Finance`, browser messages, metadata app row, backup prefix) | Rename |
| GitHub deploy | `internal/deploy/github.go`, `frontend/src/pages/server/ServerDeploy.tsx`, `app.go` | User-Agent `Decora`, deploy key titles, key paths (`~/.ssh/decora_deploy`) |
| SSH keys | `internal/sshkeys/{sshkeys.go,generate.go}`, `frontend/src/pages/server/ServerSshKeys.tsx` | Secure service `decora.sshkeys` (migration below), comment `decora@`, UI copy |
| Server / docker copy | `frontend/src/pages/server/ServerDocker.tsx`, `QuickActionDialogs.tsx`, `internal/remote/docker_apps.go` (new app defaults) | Remove old name from UI copy; new default DB/user `decora` |
| Ephemeral `/tmp` paths | `internal/remote/{webserver.go,quickactions.go,docker.go}`, tests | Rename `/tmp/daystack-*` → `/tmp/decora-*` (no persisted state) |
| Local browser storage keys | `frontend/src/lib/theme.ts`, `commandSnippets.ts`, `index.html`, `scripts/screenshots.mjs` | `decora.theme`, `decora.terminal.snippets.v1` (no old name in production bundle) |
| Frontend package | `frontend/package.json`, `package-lock.json` | `decora-frontend` |
| Go module path | `go.mod`, all Go imports | `decora` |
| Styles comment | `frontend/src/styles/tokens.css` | Decora |
| Screenshot harness | `frontend/scripts/screenshots.mjs` | Brand Decora, title assertion, mock data names |

## 2. Migration (existing installs keep working)

| Area | Files | Migration rule |
|---|---|---|
| Data directory | `main.go`, `app_test.go` | New `Decora/data`. If it already has `hisab.db` use it. Else copy first legacy source with `hisab.db` (`Daystack/data`, then `AmarHisab/data`) into staging, verify SQLite opens + integrity + table row counts match source, then atomically rename staging into `Decora/data`. Partial copies/stale staging are discarded and redone; legacy source is never modified or deleted; re-runs are idempotent. |
| Brand default | `app.go` `migrateSettings`, `app_test.go` | Existing stored default values (`daystack`, `Daystack`, `AmarHisab`, `amarhisab`) become `Decora`; any custom brand is preserved exactly. Existing `google_sheet_name` is preserved (it points at the user's actual spreadsheet); only fresh installs default to `Decora Finance`. |
| Keychain services | new `internal/keymigrate`, `internal/servers`, `internal/sshkeys`, `internal/deploy/github.go`, `internal/finsync` | Old services `daystack.servers`, `daystack.sshkeys`, `daystack.deploy`, `daystack.finance.google` → new `decora.*`. On read/startup: read new; if absent read old, write new, read new back and verify equality; never delete old entries. Keychain denied/unavailable or verification failure returns a clear `keychain_error` and never falls back to plaintext in SQLite. |
| Backups & restore | `app.go`, `internal/finsync/sync.go`, docs | Old `Daystack-*.db` / `AmarHisab` backups copied by directory migration and still listed/restorable; new backups use `Decora-` prefix. |
| Finance edition | build scripts, `main.go`, `app.go`, `frontend/src/lib/edition.ts`, services/UI | Personal build keeps Finance exactly as today; public build excludes Finance. Existing settings with finance are filtered in public; defaults contain only public services. |
| Google OAuth app name | owner-side | Consent screen rename is cosmetic owner action; client credentials unchanged. |

## 3. Keep legacy (do not rename/delete)

- `hisab.db` database filename (kept inside `Decora/data`).
- Bundle ID `com.amadulhaque.daystack` (keep for app identity; revisit only with owner).
- GitHub repo `AmadulHaque/daystack` URL (owner decision pending).
- Default app icon (owner will supply Decora logo separately).
- Server-side persistent state: `/opt/daystack-apps` Docker app root, compose project
  prefix `daystack-<id>`, remote drop-ins `99-daystack*.conf`,
  `/var/lib/daystack/last-malware-scan`. These are live remote-server state; renaming
  them would orphan existing installs. UI copy no longer displays the old name; new
  `docker_apps.go` default database/user names use `decora`.
- Existing old keychain entries and legacy data dirs (`Daystack/data`, `AmarHisab/data`)
  are never deleted or moved in this task.
- Historical migration comment in `internal/store/migrations/0001_init.sql` stays
  immutable (already-applied schema history).
- Historical verification captures under `docs/verification/*-2026-12-11.txt` remain as
  dated records; current docs are updated to Decora.
