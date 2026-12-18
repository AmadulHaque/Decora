# Users & groups structured page verification — 2026-12-18

Branch: `feature/users-structured`, cut from clean `main` at `40602bc`.

## Scope

S12 Users page with three structured tabs: Users, Groups and Sessions; search/filter,
system-account toggle, user badges/avatars, create/edit/password/manage flows, groups
create/delete, sudo rules viewer, loading/no-match/error states.

## What was completed / fixed

- Added visible **locked** badge for locked non-root accounts (using existing locked badge
  styling; previously `locked` was never rendered).
- **Lock/Unlock account now requires confirmation** naming the user and exact effect
  (“cannot sign in with their password until unlocked”), instead of acting immediately
  from the manage modal. Removed the now-unused direct lock helper/busy state.
- Delete user dialog now names the user (“Delete deploy's account?”) alongside the
  permanent warning and optional home-directory checkbox.
- Delete group confirmation now states it **permanently** removes the group.
- Tab counts added for Groups and Sessions (Users already had one).
- Added structured initial loading/error state: `Could not read users` + backend message +
  **Try again** (revalidates the combined users/sessions query).
- Mock now includes a locked admin user (`ops`), a system account (`www-data`), and a
  corresponding `ops` group; actions are recorded (never recording plaintext passwords),
  including create/update/delete/password/lock/password and group create/delete.

## Verified behaviours (harness assertions)

- Default Users table shows 3 non-system accounts (root you/root badge, deploy admin, ops
  admin + locked badge); Show system accounts reveals `www-data` (4 rows).
- Filter `deploy` → 1 row; no-match → `No matching users.`; sudo rules viewer shows
  `Defaults` + `%sudo`.
- Create user: generated password populated (not asserted/logged), `www-data` group chip
  selected; asserts `CreateUser(qa, QA Bot, hasPassword=true, groups includes www-data)`.
- Edit `deploy` asserts `UpdateUser(deploy)`; password dialog Generate + update asserts
  `SetUserPassword(deploy, hasPassword=true)` with no plaintext password recorded.
- Manage deploy → Lock account confirm names `Lock deploy's account?`, password sign-in
  effect and `until unlocked`; confirming asserts `SetUserLocked(deploy, locked=true)`.
- Delete user dialog names `Delete deploy`, permanent warning, cannot be undone and
  `/home/deploy` (cancelled).
- Groups tab: 7 non-system groups; Show system accounts = 45 groups; filter `sudo` = 1;
  Create group asserts `CreateGroup(qa-team, gid=1500)`; Delete admin confirm names
  `Delete group admin` and permanent removal (cancelled).
- Sessions tab: 2 sessions; filter `deploy` narrows to 1.
- Initial error reload shows `Could not read users` + Try again; clearing failure and
  clicking Try again recovers to the Users table.

## Screenshots (light + dark, 16 each)

- Wide 1440×900: `docs/screenshots/users-structured/` (32 files)
- Narrow 960×640: `docs/screenshots/users-structured-narrow/` (32 files)

Files (each `-light.png` and `-dark.png`): `users-list`, `users-filter`, `users-no-match`,
`users-system`, `users-sudo-rules`, `users-create`, `users-edit`, `users-password`,
`users-manage`, `users-lock-confirm`, `users-delete`, `users-groups`,
`users-create-group`, `users-delete-group`, `users-sessions`, `users-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Users screenshot harness — PASS light + dark at 1440×900 and 960×640.

## Honest limits

- No real server accounts, passwords or groups were touched; everything ran against the
  injected mock backend (mirrors Go JSON) plus existing Go `internal/remote/users.go`
  tests. Lock and create/update/password/group-create actions were verified against
  recorded mock calls; delete user/group and lock/delete confirmations were
  confirmed/cancelled in the UI as appropriate.
- Sudo rules viewer continues to show raw sudoers text in a code block (configuration
  output where exact syntax matters); the Users/Groups/Sessions page itself is structured.
