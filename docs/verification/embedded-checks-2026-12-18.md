# Embedded unverified checks — verification report 2026-12-18

Branch: `feature/embedded-checks`, cut from clean `main` at `bae2b5e`.

## Results

### 1. Home header alignment — verified

Section heading rows align consistently: title/count on the left, search/filter and compact
action buttons on the right (`Home header` screenshots light + dark). The harness assertions
for the Servers filter/Add server row, Databases heading/Add database and no horizontal
overflow pass in both themes.

Evidence: `docs/screenshots/embedded-checks/home-{light,dark}.png`,
`home-all-enabled-*`, `home-finance-only-*`, `home-servers-collapsed-*`, `topbar-*`.

### 2. SSH keys discovered from a user-specified folder — verified

The SSH Keys page has a per-user source folder form (`Server user`, `SSH folder on server`)
with Scan and Save folder actions.

Harness assertions (light + dark):
- Saved source folder loads keys on open (`/home/deploy/.ssh` → 3 server keys).
- Switch user to root + `/root/.ssh` → Scan shows the empty state naming `/root/.ssh`.
- Set user `deploy` + `/home/deploy/.ssh` → Save folder persists the source
  (`SaveSshKeySource(deploy, /home/deploy/.ssh)`), rescans with that folder, shows the 3
  keys and highlights the saved-folder chip.

Evidence: `docs/screenshots/embedded-checks/ssh-keys-server-source-*`,
`ssh-keys-folder-empty-*`, `ssh-keys-folder-found-*`, plus existing list/create/import/
detail/reveal/delete/install screenshots.

### 3. Terminal — Highlight output, Copy output, paste, Tab completion, sudo/su prompt — verified

- Restored a working **Highlight output** action beside Copy. It selects all terminal
  output (pressed state), toggles off, and Copy now copies selected text or full output and
  clears the selection.
- Harness asserts: Highlight selects output and toggles off; Copy writes clipboard content
  (`README.md`, `whoami`) and clears selection; paste of clipboard text reaches the shell
  (`free -h`); Tab completion (`cd Doc` → `cd Documents/`); `sudo su - deploy` switches the
  prompt/user and updates the terminal tab metadata (`deploy@adaptiveproof`); `exit`
  returns to root; command library insert works.

Evidence: `docs/screenshots/embedded-checks/server-terminal-highlight-*`,
`server-terminal-copy-*`, `server-terminal-paste-*`, `server-terminal-tab-*`,
`server-terminal-deploy-*`, `server-terminal-back-*`, `server-terminal-commands-*`,
`server-terminal-files-*`, `server-terminal-editor-*`.

### 4. Web Server page light + dark — verified

Calm neutral redesign remains intact; light + dark screenshots captured from the current
build. Harness asserts Servers/Sites/Ports tabs, prerequisite strip, Caddy blocked when its
package is missing while Apache is installable, missing-privilege alert disabling Stop/
Install, and PHP site option disabled when PHP-FPM is missing.

Evidence: `docs/screenshots/embedded-checks/server-web-*` (light + dark), plus the
2026-12-17 colour audit in `docs/verification/web-server-calm-redesign-2026-12-17.md`.

### 5. PM2 own separate page — verified

- PM2 has its own sidebar item and renders outside `.wsp-page`; Web Server contains no
  `.pm2-table` / `.ws-pm2-panel` (harness assertions).
- Harness asserts: process filter, log viewer (`PM2 logs`), restart action
  (`{action: restart, name: api}`), Start process modal with all 4 runner choices
  (Node.js, Bun file, npm script, Bun script), start action payload, delete confirmation
  naming `worker` and stating files on disk are not touched, uninstall confirmation
  warning that running PM2 processes stop first + runtime/process summary, and not-installed
  state offering both **Install with Bun** and **Install with Node.js**; clicking Node.js
  sends `{action: install, runner: node}`.

Evidence: `docs/screenshots/embedded-checks/server-pm2-list-*`, `server-pm2-logs-*`,
`server-pm2-start-*`, `server-pm2-delete-*`, `server-pm2-uninstall-*`,
`server-pm2-install-*` (light + dark).

### 6. Notes Google sync — owner-config only, no auto-connect, keychain-only secrets

The codebase had **no** Notes Google sync implementation, so it was built to the security
contract in this order and the Notes plan (§15.2/§15.3):

- New backend service `internal/notessync`:
  - `Configure` saves the Google OAuth Client ID and Drive folder name in SQLite settings
    and stores the client secret only in the OS keychain (`decora.notes.google`).
  - `Status` only reads settings/keychain flags; it makes **no network calls**.
  - `Connect` is an explicit owner action (OAuth loopback + PKCE, `drive.file` scope,
    refresh token stored only in the OS keychain) and ensures the Drive folder.
  - `SyncNow` is a manual owner action: loads local folders/notes (including deleted
    tombstones), reads `decora-notes.json` in the Drive folder if present, merges by
    `updatedAt` (local wins ties, newest wins, tombstones included), uploads the merged
    snapshot, applies it to SQLite transactionally, and records `lastSyncedAt`.
  - `TestConnection` and `Disconnect` are explicit; disconnect removes the refresh token
    from the keychain and leaves Drive files untouched.
  - No startup hook, goroutine, or scheduler touches Notes sync — app never auto-connects.
- Go tests (`internal/notessync/notessync_test.go`) cover:
  - Configure stores secret only in keychain, no secret in any SQLite settings row,
    status reports not connected and makes zero HTTP requests.
  - Connect is explicit, uses `drive.file` scope, stores refresh token only in keychain,
    no secret in SQLite, Disconnect removes the keychain token.
  - SyncNow merges local + remote notes/folders (remote newer updates local, new remote
    note applied), writes snapshot to Drive, sets last sync, no secrets in settings.
  - SyncNow without connection fails and does not refresh/auto-connect.
- Settings → Connection now always exists; Finance section shows only in personal edition,
  Notes Google Drive sync shows in both personal and public builds. UI has fields labelled
  Notes Google Client ID / Client secret / Drive folder name and buttons Save notes config,
  Connect notes, Test notes connection, Sync notes now, Disconnect notes. Harness asserts:
  starts `Needs config` with zero connect calls, saving config makes zero connect calls,
  clicking Connect notes makes exactly one connection call and shows Connected + account,
  Sync notes now reports Synced, and Disconnect opens the confirmation.

Evidence: `docs/screenshots/embedded-checks/settings-connection-notes-connected-*`,
`settings-connection-notes-synced-*`, `settings-connection-notes-disconnect-*` (light + dark),
plus the Go tests above.

## Screenshots

`docs/screenshots/embedded-checks/` — 146 screenshots, light + dark (wide 1440×900, full
main harness run).

## Gates (all green)

- `go test ./...` — PASS (including new `internal/notessync` tests).
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS (personal).
- `VITE_EDITION=public npm run build` — PASS (public edition; Finance absent, Notes sync present).
- `make build` — PASS.

## Honest limits

- Notes sync is verified against fake Google OAuth/Drive HTTP servers and the injected UI
  mock; a real Google Cloud OAuth client and Drive folder were not exercised here. Sync uses
  a single JSON snapshot (`decora-notes.json`) in the chosen Drive folder with last-write-wins
  by `updatedAt` (including deletion tombstones), not per-page Markdown files/folder
  mirroring; this is a deliberately smaller sync than the full plan's §15.2 format.
- Terminal/PM2/Web Server verification uses the injected backend mock and existing Go
  backend tests; no live production server was modified.
