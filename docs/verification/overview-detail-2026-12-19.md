# Overview detail cards, storage root map, live health, nginx summary — 2026-12-19

Task branch: `feature/overview-detail` → merged to `main`; version `0.3.3`.

## Shipped

- **CPU / Memory / Swap cards are clickable** (mouse + keyboard) and open a live health dialog:
  - polls `ServerHealthDetail` every 2 seconds while open, shows a live indicator, sample count, last sample time and changing values;
  - large current percentage, usage bar, live trend chart, relevant current facts (cores/load/processes/uptime for CPU; used/total/available/swap for memory; swap used/total/swappiness/memory for swap);
  - threshold alert when a resource is high, plus top CPU or top memory process table.
- **Storage card / disk cards clickable** → compact **Storage root map** dialog:
  - folder-wise drill-down with breadcrumbs, back/up, mount filesystem/usage badge, refresh, current folder mapped size and free space;
  - composition root-map bar + legend, sorted entries with size, percent bar, **reason per folder/file** (logs, caches, temp, container data, database data, app/site files, backups, user files, archives, etc.) and protected state;
  - folders drill down; protected system paths (`/etc`, `/usr`, `lib*`, `/boot`, `/proc`, `/sys`, `/dev`, `/var/lib*`, top-level `/var` `/home` `/root` `/opt` `/srv`) are visibly locked and not selectable;
  - smooth selection: per-row checkbox, “Select manageable”, clear, selected count, per-row delete and “Delete selected”;
  - guarded delete confirmation lists exact paths, backend validates every path under the mount, rejects protected/root paths, removes with passwordless sudo when available; refreshes map and overview after delete;
  - “Open Files” shortcut opens the Files module.
- **Quick Actions storage detail view**: Disk space group now has a **Storage detail** row with Open, launching the same root-map dialog and refreshing Quick Actions on change.
- **Web Server overview card** shows **nginx ports** (deduplicated, e.g. 80, 443) and **nginx processes** (count + PIDs), and clicking the card opens the Web server module. Database card is not clickable / has no detail, as requested.
- **No separate security-violation alert panel:** per owner correction, Firewall remains the security surface; the earlier security-alert implementation was removed before commit.

## Backend

- `internal/remote/overview_detail.go`: `StorageDetail`, `StorageDelete`, `HealthDetail` with path/mount validation, protected-path checks, size/reason classification, guarded rm with sudo preamble, live `top`/`free`/`ps` sampling and health threshold alerts.
- App bindings: `ServerStorageDetail`, `ServerStorageDelete`, `ServerHealthDetail`.
- Tests: storage parsing/sorting/reasons/protection/validation, deletion parsing/error cases, health parsing/percent/alerts/processes.

## Verification

- Full live harness passed **352 captures** light + dark; the relevant captures are kept in `docs/screenshots/overview-detail-2026-12-19/` (includes `server-tab`, `quick-storage-detail`, `storage-map-root`, `storage-map-var`, `storage-selected`, `storage-confirm`, `storage-after-delete`, `health-cpu-live`, `health-memory-live`, `health-swap-live`).
- Targeted live window (1280×800): `docs/screenshots/overview-detail-live-2026-12-19/` (12 light/dark captures).
- Targeted narrow (960×640): `docs/screenshots/overview-detail-narrow-2026-12-19/` (12 light/dark captures).
- Harness assertions: clickable CPU/Memory/Swap, live polling changes value and shows 2 samples, sparkline, top processes; storage drilldown `/` → `/var` → `/var/log`, protected `/usr` disabled, selection, confirmation with exact path, delete payload `["/var/log/old.log"]`, row removed after refresh; Quick Actions storage open; Web card nginx ports 80/443 and process count; Database card has no detail; no horizontal overflow.
- Gates: `gofmt -l .` clean, `go vet ./...` clean, `go test ./...` pass; frontend `tsc --noEmit`, Vitest, production build; native `make build`; universal DMGs built/published + personal DMG smoke-launched.

## Honest limits

- Storage sizes/reasons and deletion were verified against the injected live harness mock and parser tests; no production SSH server was available in this session.
- Storage deletion is permanent and guarded by path validation + explicit UI confirmation; it is intentionally not routed through Backups.
- Live health polling uses the server SSH/local sample every 2 seconds while the dialog is open; history is kept in memory for the open dialog only.
