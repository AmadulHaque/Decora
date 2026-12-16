# Decora rename verification — 2026-12-17

Branch: `feature/rename-decora` (from clean `main`).

## Decisions

- Bundle ID kept as `com.amadulhaque.daystack` for macOS identity/permissions/keychain
  continuity; documented in `build/darwin/Info.plist` and `docs/RELEASING.md`.
- SQLite filename kept as `hisab.db` inside `Decora/data`; documented in README and
  in-app Settings → Data & saving. Old `Daystack-*.db` backups still list and restore.
- GitHub repository name/URL unchanged (`AmadulHaque/daystack`) — owner decision pending.
- Default icon unchanged (owner will supply the Decora logo).
- Finance edition split: `personal` (default, includes Finance) and `public` (excludes
  Finance from service metadata, navigation, defaults, Settings → Connection and Finance
  API bindings). Both builds use the same Decora name. New artifacts:
  `Decora-<ver>-macos-universal.dmg` and `Decora-<ver>-macos-universal-public.dmg`.
- Remote server persistent state (`/opt/daystack-apps`, `daystack-*` compose labels,
  `99-daystack*.conf` drop-ins, `/var/lib/daystack/last-malware-scan`) kept for
  compatibility; UI copy no longer displays the old name. Ephemeral `/tmp` paths,
  deploy workflow/key names, backups and user-facing strings renamed to Decora.
- Old keychain entries and legacy data directories are never deleted or moved.

## Owner-side Google OAuth step (not code)

If Google Sheets sync is used, the OAuth consent-screen app name in Google Cloud Console
still says Daystack. Rename it cosmetically:

1. Google Cloud Console → APIs & Services → OAuth consent screen.
2. Edit App name → `Decora` → Save.
3. Keep the existing OAuth Client ID and Client secret unchanged; the app continues to
   work with them. No credentials were touched by this task.

## Migration test results

`go test . -run 'TestResolveDataDir|TestSettingsMigration|TestFreshSettings|TestBackupNowAndList' -v`:

- Fresh install: returns `Decora/data`, no legacy dirs created — PASS.
- Legacy-only `Daystack/data` and `AmarHisab/data`: copied, SQLite copy verified,
  row counts match, backups copied, legacy untouched, second launch prefers Decora — PASS.
- Both exist: existing Decora data wins; Daystack preferred over AmarHisab when both
  legacy dirs exist — PASS.
- Partial copy: final dir without DB + stale staging dir redone; truncated/corrupt
  partial `hisab.db` not trusted and redone — PASS.
- Invalid/corrupt legacy DB: migration fails closed, legacy and staging untouched — PASS.
- Brand settings: legacy default names (`Daystack`, `daystack`, `AmarHisab`,
  `amarhisab`, `Amar Hisab`) become `Decora`; custom `Test` / `Muse Studio` preserved;
  existing `google_sheet_name` preserved — PASS.
- Backups: new `Decora-` prefix; legacy `Daystack-*.db` still listed for restore — PASS.

Keychain migration tests (`go test ./internal/keymigrate ./internal/servers ./internal/sshkeys ./internal/deploy ./internal/finsync`):

- Generic: read-old → write-new → verify read-back, old entry retained, idempotent,
  missing returns not-found, denied read/write and verification mismatch fail closed — PASS.
- Servers: legacy `daystack.servers` password migrated to `decora.servers`, old kept,
  credentials read without re-entry, explicit removal does not resurrect legacy;
  keychain denied returns clear error and never writes plaintext to SQLite — PASS.
- SSH keys: legacy `daystack.sshkeys` private key migrated, old kept, reveal works;
  keychain denied returns `keychain_error` — PASS.
- Deploy: legacy `daystack.deploy` GitHub token migrated, old kept, disconnect does not
  resurrect legacy token; denied keychain fails closed — PASS.
- Finance sync: legacy `daystack.finance.google` client secret + refresh token migrated,
  old kept, status reports configured/connected, disconnect does not resurrect; denied
  keychain fails closed and writes no secret to SQLite settings — PASS.

## Gate results

- `go test ./...` — PASS (all packages).
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (8 files, 36 tests).
- `cd frontend && npm run build` (personal) — PASS; bundle grep for
  `Daystack|AmarHisab` (case-insensitive) — **CLEAN**.
- `cd frontend && VITE_EDITION=public npm run build` — PASS; bundle grep — **CLEAN**.
- `make build` (personal) — PASS; `build/bin/Decora.app`, CFBundleName `Decora`,
  CFBundleExecutable `Decora`, CFBundleIdentifier `com.amadulhaque.daystack`.
- `make build-public` — PASS; same Decora bundle/name with public edition.
- Frontend dist cleaned on build (`emptyOutDir: true`) so stale chunks cannot linger.

## Screenshots (light + dark)

Personal edition (`docs/screenshots/decora/`):

- `home-light.png`, `home-dark.png` — Decora title; Your services includes Finance.
- `settings-services-light.png`, `settings-services-dark.png` — service selector with
  Finance + Connection section.
- `settings-about-light.png`, `settings-about-dark.png` — About shows App `Decora`,
  Version and `Decora/data/hisab.db`.

Public edition (`docs/screenshots/decora-public/`):

- `home-light.png`, `home-dark.png` — Decora title; Your services has Servers,
  Databases, Notes (no Finance).
- `settings-services-light.png`, `settings-services-dark.png` — Finance absent from
  service selector.
- `settings-about-light.png`, `settings-about-dark.png` — About shows App `Decora`,
  Version; no Connection section in Settings.

## Release notes

- Old `AmarHisab-0.1.0`-style artifact names cannot reappear: release script uses
  `Decora-<version>-macos-universal[-public].dmg` / `.sha256`.
- CI workflow artifact renamed `Decora-macos-universal` and builds both editions via
  the release script.
- Existing installs upgrade in place: data copied/verified into `Decora/data`, keychain
  entries copied to `decora.*` with old entries retained, `hisab.db` kept, backups restore.
