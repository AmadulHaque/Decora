# Design polish recheck — wide + narrow, light + dark — 2026-12-18

Re-verified the active page set after Domains removal and moving Backups inside Servers.

Design rule checked: compact, simple, professional; calm neutral surfaces with one accent; no clutter; no oversized elements; English UI; light + dark both complete.

## Page set (18 active pages)

Home, Server Overview, Quick actions, Terminal, SSH keys, Files, Docker, Web server, Deploy, Databases, Runtimes, PM2, Cron jobs, Processes, Users, Firewall, Backups (inside server), Notes.

## Evidence

- Wide 1440×900, light + dark: `docs/screenshots/design-recheck-2026-12-18/` — 36 captures (merged `3ac6d38`).
- Narrow 960×640, light + dark: `docs/screenshots/design-recheck-narrow-2026-12-18/` — 36 captures.
- Both runs asserted `documentElement.scrollWidth <= window.innerWidth` on every page/theme; all passed with no console errors.
- No additional product changes were required; embedded Backups keeps the compact service subbar and hides the standalone hero, and Domains/standalone Backups surfaces remain absent.

## Verification state across the remaining work

- Deploy all 8 stages re-verified: `docs/verification/deploy-recheck-2026-12-18.md` (49 captures).
- Structured pages re-verified: `docs/verification/structured-recheck-2026-12-18.md` (178 captures across Docker, Runtimes, Cron jobs, Processes, Users, Firewall).
- Files + embedded checks re-verified: `docs/verification/files-embedded-recheck-2026-12-18.md` (334 captures).
- Backups-inside-Servers live recheck: `docs/verification/backups-live-recheck-2026-12-18.md` (38 captures + native app smoke launch).

Base: `58adc6d` (main)
