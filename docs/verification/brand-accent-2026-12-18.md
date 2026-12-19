# Decora emerald-teal brand accent — 2026-12-18

Replaced the generic blue accent with the Decora logo emerald-teal family **#007264–#009b70** across the app.

## Token palette

Light:
- `--accent #007264`, `--accent-hover #005d52`, `--accent-strong #004a41`
- `--accent-soft #e1f2ef`, `--accent-soft-hover #d1eae6`, `--accent-text #006052`, `--accent-contrast #ffffff`
- `--focus rgb(0 114 100 / 0.30)`

Dark:
- `--accent #009b70`, `--accent-hover #0bab82`, `--accent-strong #007264`
- `--accent-soft #0e2f29`, `--accent-soft-hover #153d35`, `--accent-text #66d8bd`, `--accent-contrast #041a14`
- `--focus rgb(0 155 112 / 0.45)`

Contrast checks: light accent/white **5.85:1**; light accent-text/surface **7.19:1**; dark accent/contrast **5.09:1**; dark accent-text/surface **9.64:1**; accent-text/soft **6.49:1 / 8.32:1**.

## Replaced beyond tokens

- Default brand icon (`brand.ts`) and `public/favicon.svg`: emerald-teal gradient `#007264 → #009b70` with white/soft-mint logo strokes.
- All app accent-driven buttons, active tabs, switches, checkmarks, focus rings, links, progress bars, badges, chips, service hub/settings icons and Agent Connect UI now inherit the teal tokens.
- Service hub/settings icons unified to the single emerald-teal accent (Finance, Servers, Databases, Notes).
- Terminal UI chrome (focus borders, selected rows, resize/action controls, selection background) and ANSI blue/brightBlue palette switched to emerald-teal family.
- Terminal/Files type icons that were generic blue (`ft-docker`, terminal folder/docker/code) and purple code icon switched into the brand teal family.
- Category color palette and user avatar palette generic blue entries replaced with brand teal values.
- Docs (`README.md`, `docs/IMPLEMENTATION.md`) updated from blue accent to emerald-teal.
- Semantic status colours (success/income, warning, danger/expense) and third-party stack/app brand logos remain semantic/brand-specific.

## Verification

- 19-page light/dark design harness passed at 1440×900 and 960×640, including Agent Connect, Backups, Deploy, Databases, all structured pages, Home and Notes; no horizontal overflow assertions triggered.
- Screenshots:
  - `docs/screenshots/brand-accent-2026-12-18/` — 38 (19 pages × light/dark)
  - `docs/screenshots/brand-accent-narrow-2026-12-18/` — 38 (19 pages × light/dark, 960×640)
- Gates: `gofmt -l .` clean, `go vet ./...` clean, `go test ./...` pass; frontend `tsc --noEmit`, 46 Vitest tests, `npm run build` pass.
- Version bumped to `0.3.1`; universal personal + public DMGs rebuilt and published as `v0.3.1`.

Base: `c8a969c` (main)
