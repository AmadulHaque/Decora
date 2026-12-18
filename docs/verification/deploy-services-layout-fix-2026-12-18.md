# Deploy Stage 3 Services layout fix — 2026-12-18

Owner-reported live-app issue: service cards squeezed into one row, cramped "Suggested" labels, large empty space below, and Next pushed far away.

## Root cause

- `.dep-service-grid` used `repeat(auto-fill, minmax(172px, 1fr))`, fitting all six service tiles into one row at desktop widths and squeezing icon + label + Suggested chip + check into ~172px.
- The expanded Database configuration rendered inside the expanded grid cell (`grid-column: span 2`), making that grid row tall while the other tiles stayed 48px, leaving a large blank area under them and pushing the footer/Next down.

## Fix

- Service grid is now a fixed 3-column grid on desktop (`repeat(3, minmax(0, 1fr))`), 2 columns below 1100px, and 1 column below 780px.
- Service tiles use a stacked label + Suggested/Skipped chip text column with nowrap/ellipsis guard, consistent 56px height, and a compact remove button.
- Expanded service config moved out of the grid into a full-width `dep-service-detail` panel directly below the tiles, with a title row (icon, service name, Suggested chip, Remove service) and the existing config/test controls. Grid rows no longer stretch; Next stays close.
- No backend behaviour changed.

## Verification (light + dark)

Harness assertions added for Stage 3:
- service tiles occupy at least 2 rows and at most 3 columns (not squeezed into one row);
- service config is a full-width panel below the grid;
- grid height stays within normal tile rows (config does not stretch a row);
- no tile or Suggested chip overflows horizontally;
- footer/Next gap from the stage card is at most 28px.

All Deploy 8-stage runs passed in both themes at:
- 1440×900: `docs/screenshots/deploy-services-fix-2026-12-18/` (46 captures)
- 960×640: `docs/screenshots/deploy-services-fix-narrow-2026-12-18/` (46 captures)
- 1280×800 (live app window size): `docs/screenshots/deploy-services-fix-live-2026-12-18/` (46 captures)

Key evidence: each directory's `deploy-stage3-services-{light,dark}.png` and `deploy-stage3-create-confirm-{light,dark}.png`.

## Gates

- `gofmt -l .` clean; `go vet ./...` clean; `go test ./...` pass.
- Frontend `tsc --noEmit`, Vitest (10 files / 46 tests), `npm run build` pass.
- Version bumped to `0.2.1`; universal personal + public DMGs rebuilt and published as `v0.2.1`.

Base: `cf34ace` (main)
