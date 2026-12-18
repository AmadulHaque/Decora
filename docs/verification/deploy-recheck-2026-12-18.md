# Deploy 8-stage recheck — 2026-12-18

Re-verified after the Domains removal + in-server Backups release work.

- Harness mode: `DEPLOY_SHOTS=1 node scripts/screenshots.mjs deploy-recheck-2026-12-18`
- Result: PASS in light and dark; 46 screenshots in `docs/screenshots/deploy-recheck-2026-12-18/`.
- Every stage captured and asserted: Source (GitHub + zip), Stack, Services (suggested services, Test connection, explicit create confirm), Folder (Managed / Simple), Scripts, Checks, GitHub Actions templates, Review with single Deployment button, plus running/log, failure, success, Home after deploy, fast lane, empty state, project/history/rollback/settings.
- No console errors or horizontal overflow assertions triggered.

Screenshots: `deploy-stage1-github-*`, `deploy-stage1-zip-*`, `deploy-stage2-stack-*`, `deploy-stage3-services-*`, `deploy-stage3-create-confirm-*`, `deploy-stage4-folder-*`, `deploy-stage4-simple-*`, `deploy-stage5-scripts-*`, `deploy-stage6-checks-*`, `deploy-stage7-templates-*`, `deploy-final-review-*`, `deploy-running-*`, `deploy-running-log-*`, `deploy-failure-*`, `deploy-success-*`, `deploy-home-after-*`, `deploy-fast-lane-*`, `deploy-empty-*`, `deploy-home-*`, `deploy-project-*`, `deploy-history-*`, `deploy-rollback-confirm-*`, `deploy-settings-*`.

Base: `a775063` (main)
