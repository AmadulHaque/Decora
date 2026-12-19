# Decora Databases fix, design refresh, inline update + insert — 2026-12-19

Sequence followed: 1) Deploy access review/merge + v0.3.8, 2) Notes fix merge, 3) this Databases task on `feature/databases-connection-edit` from clean `main` (merge commit on main before this branch: `a47bdd5`).

## Connection problem: reproduced and real cause fixed

Audit found three concrete causes behind the “database connection problem”:

1. **No truthful test-connection existed.** The connection form saved without testing; opening a connection surfaced raw driver errors (`connection failed: dial tcp ...`) with no distinction between refused connection, wrong host/name resolution, timeout, rejected credentials, missing database, TLS failure, or SSH tunnel failure. SQLite only opened the file without proving a query could run.
   - Fix: `TestDatabaseConnection` (saved) and `TestDatabaseDraft` (form/draft, nothing persisted) both open the connection and execute a real `SELECT 1`; success is reported only when both succeed. `internal/dbstudio/errors.go` converts driver/network failures into plain English naming the cause and never includes the password. DatabaseForm now has **Test connection**, shows green `Connected successfully — the database answered SELECT 1 in N ms.` or a plain error (verbatim from the failed-test screenshot: “Could not reach the database at bad-host:5432 — the server refused the connection. Check the host, port and that the database service is running.”).
   - Tests: `TestFriendlyConnectionErrorsArePlainAndNeverLeakPassword`, `TestFriendlyConnectionTimeoutContext`, `TestTruthfulConnectionTests` (real SQLite success, unreachable Postgres failure, missing SQLite file failure — no fake success).

2. **Credentials were stored in plaintext SQLite** (`databases.password` column) and returned/stored without keychain use. This violated the secure-storage rule and left old connections with plaintext secrets.
   - Fix: migration `0019_database_security.sql` adds `has_secret` + `read_only`; database passwords are now stored only in the OS keychain (`zalando/go-keyring`, service `decora.databases`, account = connection id). SQLite `password` is never written (NULL), never returned, and never logged. Updates with a blank password keep the existing keychain entry; deletes remove it. Legacy plaintext passwords are migrated at startup (`MigrateSecrets`) into the keychain and the SQLite column is cleared only after a successful keychain write; migration is idempotent.
   - Tests: `TestDatabaseSecretRetentionUsesKeychainOnly` (checks raw SQLite column is empty/null, keychain has secret, credentials read it, delete removes it), `TestDatabaseMigrateLegacyPlaintextSecrets` (legacy row migrated, SQLite cleared, credentials work, second run 0).

3. **Read-only safety and safe writes were absent.** There was no read-only connection option and no PK-guarded row update/insert path.
   - Fix: `readOnly` option in connection form + backend `Query` guard (read-only connections reject write SQL too); alongside the new grid edit gates below.

## Safe inline update, insert, pagination

- `internal/dbstudio/edit.go`:
  - `TableSchema` introspects columns/types/nullability/defaults/PK/auto-increment for SQLite, PostgreSQL and MySQL. Tables without a primary key are marked non-editable with a plain reason; UI shows a warning and offers no edit/insert.
  - `TablePage` adds stable PK-ordered `LIMIT/OFFSET` pagination (100 rows/page, max 500; never loads a whole large table).
  - `UpdateRow`: requires exact PK identity, validates every column against introspected schema, coerces values by type (integer/float/bool validation), builds identifiers only from validated schema names, uses placeholder SQL (`$n` Postgres, `?` MySQL/SQLite) for every value and identity, runs inside a transaction, and rejects anything other than exactly one affected row. Failure messages say what failed and “Nothing was saved.” Read-only connections rejected (`This connection is read-only. Editing and inserting are disabled.`).
  - `InsertRow`: validates required columns (`NOT NULL` with no default and not auto-increment), accepts optional/default columns, type-coerces, parameterised INSERT or `DEFAULT VALUES`, single-row transaction, read-only/no-PK/validation errors in plain words.
- Frontend `DatabaseTab`:
  - Compact Decora grid-first layout: connection title + live `Connected` / `Reconnect failed` / `Connection error` chip, read-only badge, sidebar database/schema/table filter, table count, typed column headers with PK marker, quick filter over current page, pagination footer.
  - Click any editable cell → inline editor; committed cell is visibly marked (emerald soft highlight + dot); pending bar names row identity; **Review & save** opens a confirm dialog showing table, primary key identity, and each column old → new. **Discard** leaves data untouched. Errors keep pending changes visible with the plain reason.
  - **Insert row** opens a schema-driven form (required `*`, auto-generated columns explained, defaults/NULL placeholders); **Review row** opens confirm dialog showing the full row to insert; cancel/back leaves data unchanged.
  - No edit cells/insert button for read-only connections or no-PK tables.
- Tests added:
  - `TestSQLiteTableSchemaUpdateInsertReadOnlyAndPagination`: schema PK/auto-increment, insert required validation, quote-safe value (`O'Reilly; DROP TABLE customers`) via parameter binding, identity mismatch rejected with no change, pagination rows 3–4, no-PK table blocked, updates read back.
  - `TestReadOnlyConnectionRejectsWrites`: update, insert, and SQL write rejected; SELECT still works.
- Frontend harness (`DATABASES_FIX_SHOTS=1`, light + dark, 16 captures passed): failed/successful form test, connected grid, inline edit + confirm dialog (table/PK/old→new), discard unchanged, insert + confirm, reconnect persistence of updated/inserted rows, no-PK warning and absent affordances, read-only saved from form with absent edit/insert.

## Screenshots (capture output only, ignored by git)
`docs/screenshots/databases-fix-2026-12-19/`
- `db-connection-error-{light,dark}.png`
- `db-connection-tested-{light,dark}.png`
- `db-grid-{light,dark}.png`
- `db-confirm-update-{light,dark}.png`
- `db-confirm-insert-{light,dark}.png`
- `db-after-save-{light,dark}.png`
- `db-no-pk-{light,dark}.png`
- `db-readonly-{light,dark}.png`

## Gates (2026-12-19)
- `go test ./...` — PASS (all packages, including new database/keychain/edit/pagination/read-only tests and store migration count 19).
- `npx tsc --noEmit` — PASS.
- `npm test -- --run` — PASS (11 files, 50 tests).
- `npm run build` — PASS.
- `DATABASES_FIX_SHOTS=1 VIEWPORT=1440x900 node scripts/screenshots.mjs databases-fix-2026-12-19` — PASS, 16 screenshots.

## Notes on scope/honesty
- TablePlus was treated as UX reference only (connection clarity, grid-first, inline edit with explicit commit, insert, safe mode, small filters); no TablePlus code/assets/layout copied.
- No live external PostgreSQL/MySQL server was available here; those paths are covered by real SQLite end-to-end tests, real unreachable-host failure tests, and connector/unit tests. Live credentials/server access is required to run a live remote edit/insert proof, and that is not claimed.
- Existing Notes/Deploy/data untouched by this task; no Excel/Google Sheets or Finance changes.

READY FOR DATABASES VERIFY
