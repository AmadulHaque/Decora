# Firewall structured page verification — 2026-12-18

Branch: `feature/firewall-structured`, cut from clean `main` at `6ef22d1`.

## Scope

S13 Firewall page: status card, structured rules table with numbered actions/from/comments,
UFW vs iptables engine switch (iptables read-only), quick rules (SSH/HTTP/HTTPS), add rule
modal + validation, delete rule confirmation, default policies modal, enable/disable
confirmation, installed/inactive/empty/loading/error states.

## What was completed / fixed

- **Quick-add SSH/HTTP/HTTPS now opens a confirmation** naming the port/protocol and exact
  effect (“Add an incoming allow rule for TCP port 22 from anywhere to UFW?”), instead of
  adding the rule immediately.
- Delete rule confirmation now names index, action, target and source, and warns the rule
  is removed from UFW immediately.
- Default policies form shows an inline warning when Incoming is set to `allow` (“lets
  every port through unless a specific rule blocks it”).
- Initial error state is now a structured status card (`Could not read firewall rules` +
  backend message + **Try again**), matching the status card visual language instead of a
  bare error banner + Retry.
- Mock supports installed/active/empty/error flags and records firewall actions; status
  supports inactive and not-installed states.

## Verified behaviours (harness assertions)

- UFW active: 8 rules; status title `UFW is active`, logging `on (low)`.
- Quick add SSH confirm shows `Allow SSH?`, incoming allow TCP port 22 from anywhere, UFW;
  confirming asserts `add(rule=allow, direction=in, port=22, protocol=tcp)`.
- Add rule form selects `limit`, port `8999`, from `203.0.113.0/24`, comment `Admin
  staging`; submits and asserts exact action payload.
- Invalid port (`not-a-port`) shows `Use a single port…` validation error in the modal.
- Delete rule 4 confirm names `ALLOW OUT 5432/tcp from Anywhere` + immediate removal warning
  (cancelled).
- Default policies: choosing Incoming `allow` shows the warning; saving resets Incoming
  `deny` and asserts `defaults(incoming=deny, outgoing=allow, routed=deny)`.
- Disable firewall confirm names every port becoming reachable (cancelled); inactive state
  shows `UFW is inactive` + Enable; Enable confirm warns SSH may drop if not allowed
  (cancelled).
- iptables engine switch shows `iptables is active`, `Read-only view`, and zero delete
  buttons; switches back to UFW.
- Not-installed state shows `UFW is not installed` + `Not available`; empty rules state
  shows `No rules yet`.
- Initial error reload shows structured error card with title/backend message; clearing
  failure and clicking Try again recovers to the 8-rule table.

## Screenshots (light + dark, 13 each)

- Wide 1440×900: `docs/screenshots/firewall-structured/` (26 files)
- Narrow 960×640: `docs/screenshots/firewall-structured-narrow/` (26 files)

Files (each `-light.png` and `-dark.png`): `firewall-ufw`, `firewall-quick-confirm`,
`firewall-add-rule`, `firewall-add-error`, `firewall-delete-confirm`,
`firewall-defaults-warning`, `firewall-disable-confirm`, `firewall-inactive`,
`firewall-enable-confirm`, `firewall-iptables`, `firewall-not-installed`,
`firewall-empty`, `firewall-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Firewall screenshot harness — PASS light + dark at 1440×900 and 960×640.

## Honest limits

- No production firewall was modified; all flows ran against the injected mock backend
  (mirrors Go JSON) plus existing Go `internal/remote/firewall.go` tests. Destructive
  actions (delete, disable, enable, defaults) were verified against recorded mock calls or
  cancelled at confirmation; production safety remains enforced by the dialogs and UFW
  guard.
