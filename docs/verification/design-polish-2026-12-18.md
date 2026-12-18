# Decora 19-page design polish + final verification — 2026-12-18

Branch: `feature/decora-design-polish`, cut from clean `main` at `de14489`.

## Design rule applied

Compact, simple, professional; calm colours with one accent; no clutter; no oversized
elements; match the best existing Decora pages (Home, Servers Overview, Deploy, Notes,
calm Web Server); light + dark both perfect; English-only, simple clear words.

## Audit result across all 19 pages

All 19 pages were captured in one clean state in light + dark at 1440×900 and 960×640.

- **Fonts/spacing/tokens:** all pages use the shared tokens (`--bg`, `--surface`,
  `--surface-2/3`, `--border`, `--text*`, `--accent`, semantic `income/warning/expense`),
  shared card radius/shadow, shared small buttons and 6px status dots.
- **Calm colour:** Web Server already neutral after the 2026-12-17 redesign; Docker/Deploy
  keep brand icons only where they identify stacks/apps; Domains/Backups use semantic
  status colour only. **Quick actions was the remaining colourful outlier** — all five
  group/row icon tiles used different saturated tints (blue/red/green/amber). They now use
  neutral `--surface-2` tiles and `--text-muted` icons; semantic values remain text colours
  and the hero mark keeps the single accent.
- **Oversized elements:** Deploy stage card compacted to 240px minimum (Stage 6 no longer
  has a huge empty card); the rest are compact tables/cards using shared density.
- **Clutter:** service remove control in Deploy is a small 22px round ghost button;
  Cron system files are parsed structured rows (no raw `<pre>`); Process details are a
  structured key/value grid; process details and rows keep only needed actions; jargon
  “tail” renamed to “Logs”; terminal selection colour slightly calmed.
- **Alignment:** Home heading rows, server page toolbars, service tabs and action buttons
  align on the same baseline; screen titles use one heading pattern per page type.
- **No overflow:** `DESIGN_SHOTS` asserts `documentElement.scrollWidth <= window.innerWidth`
  on every page at 1440×900 **and** 960×640; all 19 pages pass in light and dark.

## Final 19-page verification table

Legend: ✅ = verified with evidence (screenshots + gates). All pages pass
`go test ./...`, `gofmt`/`go vet`, frontend typecheck, frontend tests (10 files, 46 tests),
frontend build and `make build` at the current `main`.

| # | Page | Status | Branch / merged commits | Light+dark evidence |
|---|---|---|---|---|
| 1 | Home | ✅ Verified (header alignment + cards) | `feature/embedded-checks` ccc285b → merge de14489 | `docs/screenshots/design-polish/design-home-{light,dark}.png`, narrow variant; `docs/screenshots/embedded-checks/home-*` |
| 2 | Server Overview | ✅ Verified | `feature/decora-design-polish` (audit/screens); overview implementation existing | `docs/screenshots/design-polish/design-overview-{light,dark}.png`, narrow variant |
| 3 | Quick actions | ✅ Verified; icon tiles neutralized | `feature/decora-design-polish` | `docs/screenshots/design-polish/design-quick-actions-{light,dark}.png`, narrow variant; existing `embedded-checks` QA dialogs |
| 4 | Terminal | ✅ Verified (Highlight, Copy, paste, Tab, sudo/su prompt) | `feature/embedded-checks` ccc285b → merge de14489; earlier `feature/terminal-copy-editor` 378a92f | `docs/screenshots/embedded-checks/server-terminal-{highlight,copy,paste,tab,deploy,back,commands,files,editor}-{light,dark}.png`; design-polish terminal |
| 5 | SSH keys | ✅ Verified (server folder discovery `/home/deploy/.ssh`, save/scan, create/import/reveal/install) | `feature/embedded-checks` ccc285b → de14489; earlier `feature/ssh-keys-manager` | `docs/screenshots/embedded-checks/ssh-keys-folder-{empty,found}-*` + full SSH suite light/dark |
| 6 | Files | ✅ Verified (type icons, filter/empty/error, permissions, editor) | `feature/files-structured` eadf8da → merge 9e5e574 | `docs/screenshots/files-structured/` (22 files light+dark); design-polish files |
| 7 | Docker | ✅ Verified (6 tabs, apps/logs, network, prune, daemon states) | `feature/docker-structured` 3f8083f → merge e097260 | `docs/screenshots/docker-structured/` + narrow (50 each) |
| 8 | Web server | ✅ Verified calm redesign, light+dark; no PM2 embedded | `feature/web-server-calm-redesign` 43240dc → merge 4f83287; re-verified in `feature/embedded-checks` | `docs/screenshots/embedded-checks/server-web-*-{light,dark}.png`; `webserver-calm-after*` |
| 9 | Deploy | ✅ Final-tested all 8 stages; compact stage card | `feature/deploy-final-test` 7609bee → merge 0adba3c; earlier `feature/deploy-smooth` c4d4619 | `docs/screenshots/deploy-final-test/` + narrow (46 each); deploy-smooth-suite |
| 10 | Databases | ✅ Verified design + existing flows; no overflow | `feature/decora-design-polish` screenshots; backend existing | `docs/screenshots/design-polish/design-databases-{light,dark}.png`, narrow variant |
| 11 | Runtimes | ✅ Verified (Node/Bun/Go/PHP, install/default/uninstall, empty/error) | `feature/runtimes-structured` 54d19c8 → merge 702ae20 | `docs/screenshots/runtimes-structured/` + narrow (14 each) |
| 12 | PM2 | ✅ Verified separate page, add/log/delete, Node+Bun choices, uninstall confirm | `feature/pm2-separate-page` ce313eb; re-verified in `feature/embedded-checks` ccc285b | `docs/screenshots/embedded-checks/server-pm2-*-{light,dark}.png`; design-polish pm2 |
| 13 | Cron jobs | ✅ Verified (structured user/system atoms, add/variable/raw/log, delete, error/empty) | `feature/cron-structured` e42f55b → merge af737f7 | `docs/screenshots/cron-structured/` + narrow (20 each) |
| 14 | Processes | ✅ Verified (Processes/Services/Ports, structured details, signals, confirms, error) | `feature/processes-structured` 13e4404 → merge 40602bc | `docs/screenshots/processes-structured/` + narrow (36 each) |
| 15 | Users | ✅ Verified (Users/Groups/Sessions, create/edit/password/lock/delete, sudo rules, error) | `feature/users-structured` d54cf7e → merge 6ef22d1 | `docs/screenshots/users-structured/` + narrow (32 each) |
| 16 | Firewall | ✅ Verified (UFW rules, confirm quick-add/delete/disable/enable, defaults warning, iptables read-only, states) | `feature/firewall-structured` c3311f7 → merge bae2b5e | `docs/screenshots/firewall-structured/` + narrow (26 each) |
| 17 | Domains | ✅ Verified (list/detail/import/check-all/alerts/SSL/RDAP/DNS, light+dark) | `feature/domains-service` fb4ca0c..a5f8572 → merge a9192f6 | `docs/screenshots/domains/` + narrow (40 each); design-polish domains |
| 18 | Backups | ✅ Verified (jobs/history/runs/restore/retention/scheduler/alerts, light+dark) | `feature/backups-service` 59debd7..b529f1e → merge 9bdab4e | `docs/screenshots/backups/` + narrow (60 each); design-polish backups |
| 19 | Notes | ✅ Verified folders/editor/search + owner-config Google sync, no auto-connect, keychain-only secrets | `feature/embedded-checks` ccc285b → merge de14489; earlier `feature/notes-folders` 7370d4e | `docs/screenshots/embedded-checks/notes-*` and `settings-connection-notes-*` light/dark; design-polish notes |

Plus Settings → Connection (Notes Google Drive sync, keychain-only) captured in
`embedded-checks/settings-connection-{light,dark}.png` and notes-*.

## Design-polish screenshots

- Wide 1440×900: `docs/screenshots/design-polish/` — 38 files (19 pages × light/dark)
- Narrow 960×640: `docs/screenshots/design-polish-narrow/` — 38 files (19 pages × light/dark)
- Overflow assertion on every capture: PASS at both sizes, both themes.

## Gates (final)

- `go test ./...` — PASS (all packages, including new `internal/notessync` tests).
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS; `VITE_EDITION=public npm run build` — PASS.
- `make build` — PASS (`build/bin/Decora.app` rebuilt).

## Honest limits (unverified live)

- No real production server, real SSH deploy, real GitHub repo, real Google OAuth/Drive,
  real firewall/user/cron/process changes were executed in this environment. Server pages
  are verified through the injected-backend UI harness (mirrors Go JSON shapes) plus Go
  unit tests; destructive actions were confirmation-tested against mocks or cancelled.
- Deploy final-test, Domains live SSL/RDAP/DNS, Backups remote storage/restore, and Google
  Notes sync should still be smoke-tested by the owner against a throwaway server/account
  before relying on them in production.
- Finance pages are personal-edition only and were not part of the 19-page server/Home/
  Domains/Backups/Notes design pass; the public edition build check passes with Finance
  omitted.
