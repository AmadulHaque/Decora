# Decora Chat database security hardening, attachment fix, Overview navigation — 2026-12-19

Branch: `feature/decora-chat-security` → merged to `main`; release `0.3.5`.

## Attachment fix (BUG 1)

- Plus/attach button is now **always visible** in the composer, including non-vision models such as DeepSeek (`deepseek/deepseek-chat`).
- **Text files (.txt/.md/.json/.csv/.log/.yml/.xml) attach and send on ANY model**; content is read, secret-redacted and sent as context (OpenAI-compatible/Anthropic/Gemini paths already support text attachment parts).
- **Images** attach only on vision-capable models; on non-vision models the composer shows a clear message: “This model does not support images. Attach a text file … or choose a vision-capable model.” and does not add the image chip.
- Attached files render as chips with name + remove button before sending; chips clear after send.
- Backend `prepareAttachments` allows text attachments regardless of image capability and raises the explicit image message only for image parts.
- Verified: vision model attaches `.txt` + PNG and sends both; non-vision DeepSeek attaches/sends `.md` and rejects PNG with the clear toast.

## Security fixes (all 8 items)

1. **Allowlist bypass closed**: `database_tables`, `database_query`, `database_execute` no longer accept a `database_name` override (removed from schemas; non-empty override is explicitly rejected). All calls use `db.DatabaseName` from the opted-in saved connection. Test covers override attempts on all three tools and asserts no Studio calls occur.
2. **Strict read-only SQL validation** (`sqlguard.go`): tokenizer handles strings, quoted identifiers, dollar quotes, `--` and `/* */` comments. Rejects multiple statements, `SELECT … INTO`, `EXPLAIN ANALYZE` (including parenthesized options), `FOR UPDATE/SHARE`, all data-modifying/DDL keywords in `SELECT`/`WITH`/`VALUES`/`TABLE`, data-modifying CTEs (`WITH … DELETE/UPDATE/INSERT`), and `PRAGMA` assignments/non-allowlisted pragmas; allows read-only introspection pragmas only. Tests cover each bypass and safe statements.
3. **Provider copy masked + capped**: every read tool result passes through provider-safe JSON before the AI provider sees it. Database results mask secret/PII columns (`password`, `token`, `secret`, `hash`, `phone`, `email`, etc. and owner-blocked columns) with `[masked]`, redact secrets/emails/phones in strings, hard-cap to **25 rows** and **12,000 bytes** before provider delivery, and report truncation in the tool message. Owner-visible audit/read summary stays richer (original row count, statement, timing).
4. **Read/query audit**: every successful or failed read tool (including `database_query` and `database_tables`) writes a paginated `read` audit event with server, tool, module, statement summary, row count, duration ms, decision and error. New migration `0017` adds `statement`, `rows_count`, `duration_ms` columns; Audit page shows SQL + rows/time.
5. **Database-level read-only protection**: new dbstudio `QueryReadOnly` runs `database_query` in a read-only transaction/session where supported (Postgres/MySQL `BEGIN READ ONLY`, SQLite `PRAGMA query_only = ON`), with an 8-second statement timeout and hard **200-row** cap. Agent `database_query` uses only this path; SQLite tests verify write rejection and row cap.
6. **Write safety**: `database_execute` validates single statement + not read-only + sensitive blocklist; preview shows **affected-row estimate** (where possible), an explicit **“No rollback snapshot/backup is available for database writes”** warning when no matching backup job exists, or notes a matching per-DB backup job that is triggered before execution (write aborts if that backup cannot start). UPDATE/DELETE **without WHERE** are marked destructive/critical and require typed **DELETE** confirmation; UPDATE-with-WHERE is high risk, DELETE-with-WHERE high risk. Approval card renders markdown preview + a no-rollback warning banner.
7. **Cross-module bypass closed**: `files_read` blocks `.env`, `.env.*`, `.pgpass`, `.my.cnf`, `wp-config.php`, `config/database.php`, credentials/service-account/secrets files and private keys; `files_list` hides those entries; `files_rename` blocks moving credential files. `terminal_exec` preview/execute blocks commands touching those files, `printenv`, or bare `env`. The **All** permission preset shows a clear inline warning that it grants **Terminal + Files + Databases** together (run shell commands, read/edit files, query opted-in databases) and persists test coverage.
8. **Sensitive table/column blocklist**: new “Sensitive tables & columns blocklist” textarea in Decora AI Settings → Permissions (migration `0017` `sensitive_blocklist`). Syntax `table`, `table.column`, `schema.table.column`; normalized/deduped; `database_tables` hides blocked tables and tables referenced by blocked columns; `database_query`/`database_execute` reject statements touching blocked tables/columns or `SELECT *` from a table with blocked columns; provider masking also masks blocked columns.

Everything previous remains: per-module permissions, database opt-in, approval cards, keychain-only provider keys, redaction, untrusted-data wrapping, token/cost caps, rules, pagination, presets, Decora Chat layout.

## Add-on: Overview card navigation

- All Overview **service cards** (Web server → Web server, Database → Databases, Docker → Docker, Firewall → Firewall), **SSH/Cron daemon buttons** (→ SSH keys / Cron jobs), and a new compact **Modules** panel (15 shortcuts: Quick actions, Terminal, SSH keys, Files, Docker, Web server, Deploy, Backups, Databases, Runtimes, PM2, Cron jobs, Processes, Users, Firewall) navigate to that module via `onOpenSection`.
- Cards are real buttons with hover border/tint, subtle chevron (translate on hover), pointer cursor, focus-visible ring, light/dark accent styling.
- CPU / Memory / Swap cards keep live detail dialogs; Storage cards/Root map and Quick Actions storage detail unchanged.
- Harness clicks every one of the 15 module cards, 4 service cards, and both daemon buttons and waits for each destination page in light/dark.

## Verification

- Go: `gofmt -l .` clean, `go vet ./...` clean, `go test ./...` pass. New tests: SQL validator bypass suite (WITH-DELETE/UPDATE/INSERT, SELECT INTO, OUTFILE/DUMPFILE, multi-statement, EXPLAIN ANALYZE, PRAGMA writes, FOR UPDATE/SHARE, unterminated comment); allowlist override on all DB tools; sensitive table/column blocking & blocklist normalization; provider masking/caps + read audit; write preview safety/estimate/no-rollback/backup hook/typed DELETE approval; files/terminal credential blocks; non-vision text attachment + image rejection; SQLite read-only guard + 200-row cap; migration count 17.
- Frontend: `tsc --noEmit`, all Vitest tests pass (markdown/action render tests), production build; native `make build`.
- Harness: 44 Decora Chat security/attachment captures × light/dark × 3 viewports (1440×900, 1280×800, 960×640); 14 Overview navigation captures × light/dark × 3 viewports; full 352-capture regression passed light/dark.
- Screenshots:
  - `docs/screenshots/decora-chat-security-2026-12-19/` (44, wide)
  - `docs/screenshots/decora-chat-security-live-2026-12-19/` (44, 1280×800)
  - `docs/screenshots/decora-chat-security-narrow-2026-12-19/` (44, 960×640)
  - `docs/screenshots/overview-nav-2026-12-19/` (14, wide)
  - `docs/screenshots/overview-nav-live-2026-12-19/` (14, 1280×800)
  - `docs/screenshots/overview-nav-narrow-2026-12-19/` (14, 960×640)
- Key captures: `agent-db-approval-warning-*`, `agent-all-warning-*`, `agent-sensitive-blocklist-*`, `agent-attachment-*`, `agent-nonvision-file-*`, `agent-audit-*`, `overview-modules-*`.

## Click paths to test

| Check | Click path |
| --- | --- |
| File upload (vision) | Open server → Decora Chat → choose a vision model (Claude/GPT-4o) bottom-right → plus icon (always visible) → attach `.txt`/`.md`/image → chips appear with remove buttons → Enter/send. |
| File upload (non-vision) | Decora Chat → model picker → Provider **DeepSeek** → model **DeepSeek Chat** → plus stays visible → attach image PNG → clear “does not support images / attach a text file” toast, no image chip → attach `.md` → chip appears → send works. |
| Database allowlist override | Decora AI Settings → Permissions → Database access: only checked databases; an attempted `database_name` override is rejected by tools (see unit tests); agent cannot reach another DB on the connection. |
| Read-only SQL bypasses | Agent attempts `WITH … DELETE`, `SELECT … INTO`, multi-statement, `EXPLAIN ANALYZE`, `PRAGMA write`: `database_query` returns a clear read-only refusal; no data modified. |
| Provider masking/caps | Agent runs the same read query; provider receives masked `[masked]` columns and ≤25 rows / ≤12KB (test assertion); owner sees summarized response. |
| Read audit | Decora AI Settings → **Audit** → page list includes `read` events with SQL statement, `rows` count and `durationMs`; paginated 10/page. |
| Write safety / no-rollback | Ask agent to run `UPDATE users SET role='admin'` on opted-in DB → approval card shows SQL, estimated rows, no-rollback warning banner, requires typing **DELETE** to enable approval; approval card in screenshot `agent-db-approval-warning-*`. No rollback button appears. |
| Backup hook | If a database backup job exists for that DB, approval preview says pre-write backup job will be triggered; execution triggers it before SQL and aborts if backup cannot start. |
| Files/terminal credential block | Ask agent to read `.env` / `config/database.php` via Files or terminal `cat .env` / `printenv`: blocked with plain-language error; file list hides `.env`. |
| All preset warning | Decora AI Settings → Permissions → click **All** → amber warning “All permissions enabled together … Terminal + Files + Databases …” appears; switching preset clears it. |
| Sensitive blocklist | Decora AI Settings → Permissions → scroll to **Sensitive tables & columns blocklist** → enter lines like `users.password`, `secrets_table`, `sessions.token` → **Save permissions**; blocked tables hidden in `database_tables`, blocked queries refused, sensitive columns masked. |
| Overview → module navigation | Open server → **Overview** → click any service card (Web server/Database/Docker/Firewall), SSH/Cron daemon button, or any card in **Modules** panel → lands on that module; click **Overview** to return. CPU/Memory/Swap/Storage cards still open live detail/storage map. |

## Honest limits

- Database security tests use `fakeStudio` for provider/audit/write paths and real SQLite for the read-only transaction/row-cap path; live PostgreSQL/MySQL read-only behavior was not exercised against external servers in this session.
- Pre-write backup hook was tested with a fake backup service; real backup jobs run asynchronously via existing backup service.
- Read audit records every read tool call and may grow quickly; pagination is 10 events/page with CSV export.
- Provider-safe masking caps result rows at 25 / 12KB; owner can inspect full data in Decora modules.
