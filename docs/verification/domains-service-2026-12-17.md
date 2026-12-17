# Domains service verification — 2026-12-17

Branch: `feature/domains-service`, cut from clean `main` at `f3a6f50`.
Owner order 2026-12-17 23:48 Asia/Dhaka: build Domains first, merge to `main` and push when
green.

Phase commits:

- `fb4ca0c` — Add Domains data model and CRUD service (migration `0012_domains.sql`,
  `internal/domains` CRUD/list/search/filter/sort/summary/CSV export, status helpers,
  tests).
- `871112d` — Wire Domains service into the app and service settings (`validService`,
  defaults, one-time enable migration, app bindings, tests).
- `96f7fed` — Add SSL, RDAP and DNS checks with offline cache (interfaces, timeouts, cert
  metadata on verification failure, RDAP + whois fallback, DNS A/AAAA/CNAME/MX/TXT/NS,
  cached last-good results, tests).
- `4e8f540` — Add Domains expiry alerts and notification scheduler (thresholds, unique
  per expiry date, OS notification sink, hourly scheduler, dismiss, detail alert history,
  tests).
- `b13e945` — Add Domains bulk import and check-all background jobs (preview, paste/CSV
  parse, progress events, cancel, concurrency cap, per-item isolation, idempotent import,
  tests).
- `a5f8572` — Add Domains frontend service and screens (service selector/Home card and
  section, list/detail, add/edit form with duplicate warning, import dialog, alerts,
  settings toggle, CSS tokens only, frontend unit tests).
- Evidence commit adds `frontend/scripts/screenshots.mjs` Domains capture + mock backend,
  light/dark screenshots and this document.

## Settled defaults applied (no open decisions)

- Alerts fire at **30 / 14 / 7 / 1 days** before domain and SSL expiry. Each threshold is
  recorded once per expiry date (`domain_alerts` unique key); the nearest applicable
  threshold fires instead of repeating every passed level on first launch.
- Domains appears in **both** the public and personal builds. Existing installs get
  Domains enabled once (`domains_service_introduced` setting); after that the Settings →
  Services toggle is respected. Fresh defaults: public `servers, databases, domains,
  notes`; personal `finance, domains` (existing services and custom branding preserved).
- Built Domains before Backups; no Backups work started while Domains was open.
- Registrar field is free text with common suggestions (Cloudflare, Namecheap, GoDaddy,
  Porkbun, Hover, Dynadot, Squarespace Domains, BTCL, ExonHost, Dhakacom). No registrar
  credentials or API logins are stored anywhere.

## Data model (additive migration `0012_domains.sql`)

- `domains`: id, unique lowercase/punycode name, registrar, expiry_date, auto_renew
  (on/off/unknown), server_id FK → servers `ON DELETE SET NULL`, site_name, notes,
  timestamps. Indexes on expiry_date and server_id.
- `domain_ssl_checks`: latest + history, pruned to last 20 per domain; stores ok, issuer,
  not_before, not_after, SAN JSON, error_message.
- `domain_lookups`: rdap / whois / dns; last good payload stays available offline with
  cached flag and current error.
- `domain_alerts`: kind (domain/ssl), threshold_days, expiry_date, fired_at, dismissed_at,
  unique `(domain_id, kind, threshold_days, expiry_date)`.
- No credential columns; no secrets stored for Domains.

## Behaviour implemented

- CRUD + validation: domain format/IDNA normalization, duplicate rejection, auto-renew
  validation, expiry date validation, linked server validation; deleting a server unlinks
  (`SET NULL`), server rename is reflected live; linked server dropdown uses existing
  Servers.
- List: server-side search (name/registrar/site/notes/server), filters (all / expiring
  soon / expired / auto-renew off / linked server), sort (expiry default / name /
  registrar), pagination (`limit/offset`, max 1000), summary counts.
- Expiry status: safe >30 days, soon ≤30, critical ≤7, expired <0, unknown when no date.
- SSL: `crypto/tls` dial to port 443 with 5s timeout. Verification is enforced first; on
  failure it retries insecure only to read dates/SANs and records a problem (`ok=false`)
  with the verify error — never shown healthy. Cached result is shown offline with
  "Checked …".
- RDAP: `https://rdap.org/domain/<name>` parsed for registrar/created/expiry/status/name
  servers; whois fallback (IANA refer → registry whois) if RDAP fails.
- DNS: A, AAAA, CNAME, MX, TXT, NS via Go resolver, cached per domain; refresh button.
- "Use this expiry date" writes only after explicit click; lookups never overwrite manual
  fields.
- Alerts: startup + hourly scheduler evaluates stored dates offline, records once,
  emits Wails `domains:alert`, and calls OS notification (`osascript` / `notify-send` /
  PowerShell). Dismiss works per alert/domain; detail shows alert history.
- Bulk import: paste or CSV (`domain, registrar, expiry, auto-renew`), live preview count
  and invalid rows, background job with `domains:job` progress events, cancel, per-row
  invalid reporting, duplicate skipping, re-import idempotent. Tested with 1,053 rows /
  1,000 unique additions.
- Check all: queued background job, concurrency capped at 4, per-domain check isolation,
  progress count on/near the button, cancel; failures remain visible per card.
- Export: CSV of name, registrar, expiry, auto-renew, server, latest SSL expiry via save
  dialog (`SaveDomainsCSV`); backend also has `ExportDomainsCSV` for tests.
- UI: calm hero with stats, active alert banner, compact filter toolbar, table with
  coloured days-left, detail cards (Overview, SSL, DNS, Registration lookup with explicit
  expiry action, Alert history), add/edit modal with duplicate "Open existing" link,
  import dialog with preview/result/invalid rows, empty state. English only, light + dark
  tokens, no `window.confirm`/`window.alert` (in-app confirm modal for delete).

## Acceptance checks mapped to tests

- CRUD/duplicate/linked server/rename/unlink/status boundaries/list filters/sort/search/
  summary/export: `internal/domains/domains_test.go` (all PASS).
- SSL summary/status/problem cert/cache/prune-to-20/RDAP+DNS offline cache/failure
  isolation: `internal/domains/checks_test.go` (all PASS, fake network clients).
- Alerts 30/14/7/1 once per expiry date, no repeat on restart, notification + event fired
  once, dismiss, SSL alert, new expiry date re-fires: `internal/domains/alerts_test.go`.
- Bulk import 1,000 rows preview/result/invalid rows/idempotent re-import/quoted CSV/cancel;
  check-all failure isolation + cancel: `internal/domains/jobs_test.go`.
- Service registry/default migration/public edition: `app_test.go`, `store_test.go`
  (migration count updated to 12), `frontend/src/lib/services.test.ts`.
- Frontend helpers (validation/IDN, boundary statuses, days text, dates, progress):
  `frontend/src/lib/domains.test.ts`.

## Gate results (all green)

- `go test ./...` — PASS (all packages, including `internal/domains` and app tests).
- `gofmt -l .` and `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (9 files, 41 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS; `build/bin/Decora.app` rebuilt (22 MB Mach-O app binary).
- Screenshot harness (`DOMAINS_SHOTS=1`) — PASS with assertions: Home card warning,
  5 rows, 2 active alerts, no horizontal overflow in page/table/toolbar/header, detail
  cards/DNS groups, problem certificate labelled, duplicate warning, import preview
  invalid row + result summary + imported row appears, Settings → Services Domains row,
  empty state, at both 1440×900 and 960×640.

## Screenshots

Light + dark, 10 states × 2 themes = 20 files per directory.

- Wide 1440×900: `docs/screenshots/domains/`
  - `home-domains-{light,dark}.png`
  - `domains-list-{light,dark}.png`
  - `domains-detail-{light,dark}.png`
  - `domains-detail-problem-{light,dark}.png`
  - `domains-add-form-{light,dark}.png`
  - `domains-add-duplicate-{light,dark}.png`
  - `domains-import-{light,dark}.png`
  - `domains-import-result-{light,dark}.png`
  - `domains-empty-{light,dark}.png`
  - `settings-services-domains-{light,dark}.png`
- Narrow 960×640: `docs/screenshots/domains-narrow/` (same 10 states × 2 themes).

## Honest limits / owner checks

- Automated tests use fake SSL/RDAP/DNS clients; real network lookups were not exercised
  against a live domain in the gate environment. Default clients are implemented with
  5-second timeouts and can be checked from the app detail cards.
- OS notification delivery uses the platform commands above; unit tests assert the
  notifier is called once per threshold with a fake notifier, but the real macOS
  notification permission/banner was not triggered during the gate.
- Screenshots come from the frontend screenshot harness with an injected backend that
  mirrors the Go JSON shapes (same approach as `/docs/verification/deploy-smooth-*` and
  web-server docs); `make build` compiled the desktop app, but the signed-off GUI flow was
  not manually clicked on the owner's desktop.
- Not built (out of MVP, per brief): registrar API auto-sync, subdomain rows, renewal
  cost tracking, ENS/punycode beyond standard IDNA normalization, and any auto-renew/DNS
  mutation. Domains never changes a registrar or DNS record.
- Alerts only fire while the app runs (startup + hourly ticker); there is no background
  daemon, matching the brief.
