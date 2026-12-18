# Files structured page verification — 2026-12-18

Branch: `feature/files-structured`, cut from clean `main` at `0adba3c`.

## Scope

S5 Files page: structured file manager (not raw `<pre>`), with file/folder icons by type,
search/filter, sortable list, permission management, editor, tabs/path navigation, safe
actions and loading/empty/error states.

## What was completed / fixed

The Files manager already had the structured implementation; this pass verified it end to
end and fixed the folder-load error handling:

- Folder load failures now render a dedicated error state with a lock mark, the backend
  message and a **Try again** button, instead of misleadingly showing “This folder is
  empty”. Stale entries from the previous folder are cleared while a new uncached folder
  loads.
- Screenshot harness now covers Files type icons (`ft-folder`, `ft-code`, `ft-config` in
  `/var/www/html`), filter narrowing, no-match empty state, empty folder, failed folder
  load + Try again recovery, and delete confirmation naming the exact absolute path.
- Shared harness also fixed a strict locator (`Backup` vs `Backups`) so the full light and
  dark runs complete.

Existing Files implementation already includes: tabs + path bar + breadcrumbs with direct
path editing, search filter, sortable Name/Size/Modified columns, file/folder icons mapped
by type (`fileIcons.ts` with unit tests), permissions column clickable per row + toolbar
Permissions dialog with mode/symbolic diff, world-writable and folder-execute warnings and
review-before-apply confirmation, editor modal with type label, new file/folder/rename/
upload/download/cut/copy/paste/delete, hidden-file toggle, `sudo` indicator, empty state,
spinner loading state, and backend error banner.

## Evidence (light + dark, 22 screenshots)

Directory: `docs/screenshots/files-structured/`

- `server-files-{light,dark}.png` — root listing, tabs/path/toolbar/table
- `server-files-types-{light,dark}.png` — `/var/www/html` with folder, config and code
  type icons (assets, `.env`, app.js, index.html, styles.css)
- `server-files-no-match-{light,dark}.png` — filter with no matching entries
- `server-files-empty-{light,dark}.png` — empty folder state
- `server-files-error-{light,dark}.png` — permission-denied folder error state with Try
  again (asserted + recovery verified in harness)
- `server-files-delete-confirm-{light,dark}.png` — delete dialog names
  `/var/www/README.md` and “This cannot be undone.”
- `server-file-new-folder-{light,dark}.png` — new folder dialog
- `server-files-hidden-{light,dark}.png` — hidden files shown; toggle hide/show asserted
- `server-file-editor-{light,dark}.png` — file editor modal with type label
- `server-files-permissions-{light,dark}.png` — role/read/write/execute permission grid
- `server-files-permissions-confirm-{light,dark}.png` — current → new diff review
  (`0644 → 0604`); Apply asserted against mock `ChmodServerFile` result for
  `/root/.bashrc` mode `0604`

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests, including `fileIcons.test.ts`).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Files screenshot harness — PASS in light and dark.

## Honest limits

- Verification is against the injected mock backend in the UI harness (mirrors Go JSON)
  plus Go backend tests; no live SSH server was used for this pass. Remote file/permission
  behaviour still relies on existing backend tests and owner live use.
- Loading state is implemented (spinner) but the harness mocks resolve immediately, so no
  loading screenshot was captured.
