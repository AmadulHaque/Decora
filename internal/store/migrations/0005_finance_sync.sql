CREATE TABLE finance_sync_state (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE finance_sync_outbox (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    entity     TEXT NOT NULL,
    row_id     TEXT NOT NULL,
    op         TEXT NOT NULL CHECK (op IN ('upsert','delete')),
    created_at TEXT NOT NULL
);

CREATE INDEX idx_sync_outbox_entity ON finance_sync_outbox(entity, row_id);

CREATE TABLE finance_sync_log (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    at      TEXT NOT NULL,
    level   TEXT NOT NULL,
    message TEXT NOT NULL
);

ALTER TABLE categories ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';

UPDATE categories SET updated_at = created_at WHERE updated_at = '';
