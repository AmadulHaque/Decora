# Files structured + embedded checks recheck — 2026-12-18

Full personal-edition harness flow re-run after the Domains removal + in-server Backups release work.

- Mode: `node scripts/screenshots.mjs full-recheck-2026-12-18`
- Result: PASS (exit 0), 334 light/dark captures in `docs/screenshots/full-recheck-2026-12-18/`.
- The only console error reported is the intentional simulated page-crash test used to verify the recovery UI; all real flows reported none.

## Files structured page (S5)

Verified end-to-end in both themes: root listing, type icons (`/var/www/html`), filter and no-match state, empty folder, permission-denied error + Try again recovery, delete confirmation naming the exact absolute path, hidden-files toggle, file editor, permissions dialog and diff confirmation/apply. Captures: `server-files-*`, `server-file-*`.

## Embedded checks

| Check | Verified | Evidence |
| --- | --- | --- |
| Home header alignment | Section titles, filters and compact actions align on one row; no horizontal overflow | `home-*`, `home-all-enabled-*`, `home-finance-only-*`, `home-servers-collapsed-*`, topbar captures |
| SSH keys from user-specified folder | Saved `/home/deploy/.ssh` loads 3 keys; root `/root/.ssh` empty state; switching back and Save folder rescans with `/home/deploy/.ssh` | `ssh-keys-folder-empty-*`, `ssh-keys-folder-found-*` + SSH suite |
| Terminal | Highlight output selects/toggles; Copy clipboard + clears selection; paste reaches shell; Tab completion; `sudo su - deploy` changes prompt/user and `exit` returns | `server-terminal-highlight-*`, `server-terminal-copy-*`, `server-terminal-paste-*`, `server-terminal-tab-*`, `server-terminal-deploy-*`, `server-terminal-back-*` |
| Web Server light + dark | Servers/Sites/Ports tabs, prerequisite strip, missing-package disabled controls, PHP option gating; no PM2 embedded | `server-web-*`, `server-web-available-*` |
| PM2 own page | Separate sidebar page; filter/log/restart/start/delete/uninstall confirms; Node.js + Bun install choices; not-installed state | `server-pm2-*` (list, logs, start, install, uninstall, delete) |
| Notes Google sync | Owner-configured connection only; keychain-only secret/token; manual Connect/Sync/Disconnect states; never auto-connects | `settings-connection-notes-connected-*`, `settings-connection-notes-synced-*`, `settings-connection-notes-disconnect-*`, `notes-*` |

Also re-verified in the same flow: Servers, Databases, Finance (personal edition), Notes, Settings, Home service toggles with the reduced service set (Finance, Servers, Databases, Notes), delete confirms, and recovery UI.

Base: `c4bd032` (main after structured page recheck merge)
