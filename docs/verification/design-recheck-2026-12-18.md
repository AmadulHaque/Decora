# Design recheck after Domains removal + in-server Backups — 2026-12-18

Continuation of the 19-page verification sequence after the owner correction.

- Domains service removed from the app, so the active page set is **18 pages** (15 original server pages + new in-server Backups = 16 server pages, plus Home and Notes).
- Backups is verified inside a connected server as its own section; standalone Backups and duplicate Settings → Backups are gone.
- Light + dark screenshots: `docs/screenshots/design-recheck-2026-12-18/` (36 images = 18 pages × 2 themes).
- Harness asserted no horizontal overflow on every captured page and no console errors were reported.

## Page evidence

| Page | Light | Dark |
| --- | --- | --- |
| Home | design-home-light.png | design-home-dark.png |
| Server Overview | design-overview-light.png | design-overview-dark.png |
| Quick actions | design-quick-actions-light.png | design-quick-actions-dark.png |
| Terminal | design-terminal-light.png | design-terminal-dark.png |
| SSH keys | design-ssh-keys-light.png | design-ssh-keys-dark.png |
| Files | design-files-light.png | design-files-dark.png |
| Docker | design-docker-light.png | design-docker-dark.png |
| Web server | design-web-server-light.png | design-web-server-dark.png |
| Deploy | design-deploy-light.png | design-deploy-dark.png |
| Databases | design-databases-light.png | design-databases-dark.png |
| Runtimes | design-runtimes-light.png | design-runtimes-dark.png |
| PM2 | design-pm2-light.png | design-pm2-dark.png |
| Cron jobs | design-cron-jobs-light.png | design-cron-jobs-dark.png |
| Processes | design-processes-light.png | design-processes-dark.png |
| Users | design-users-light.png | design-users-dark.png |
| Firewall | design-firewall-light.png | design-firewall-dark.png |
| Backups (inside server) | design-backups-light.png | design-backups-dark.png |
| Notes | design-notes-light.png | design-notes-dark.png |

Additional focused evidence for this change (destinations, forms, history, restore, retention, empty states, Home/Settings removal checks):

- `docs/screenshots/backups-in-server-2026-12-18/` (34 images)
- `docs/verification/backups-in-servers-2026-12-18.md`

## Notes

- Domains is intentionally absent from this list per the owner correction. There are no active routes, sidebar/new-tab entries, Home card, service selector entry or Settings toggle for Domains or for a standalone Backups service.
- All page captures use the production frontend build driven by the injected in-memory backend. No production server, GitHub repo, S3 bucket or Google Drive account was touched.
