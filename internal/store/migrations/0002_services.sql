-- 0002_services.sql — saved servers, database connections and notes.
-- Secrets are stored locally in SQLite and never returned to the frontend.

CREATE TABLE servers (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    host                 TEXT NOT NULL,
    port                 INTEGER NOT NULL DEFAULT 22,
    username             TEXT NOT NULL,
    auth_type            TEXT NOT NULL CHECK (auth_type IN ('password','key')),
    password             TEXT,
    key_path             TEXT,
    key_passphrase       TEXT,
    group_name           TEXT,
    sort_order           INTEGER NOT NULL DEFAULT 0,
    host_key_fingerprint TEXT,
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL
);
CREATE INDEX idx_servers_order ON servers(sort_order, name);

CREATE TABLE databases (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    engine        TEXT NOT NULL CHECK (engine IN ('postgresql','mysql','sqlite')),
    host          TEXT NOT NULL DEFAULT '',
    port          INTEGER NOT NULL DEFAULT 0,
    username      TEXT NOT NULL DEFAULT '',
    password      TEXT,
    database_name TEXT NOT NULL DEFAULT '',
    file_path     TEXT,
    server_id     TEXT REFERENCES servers(id) ON DELETE SET NULL,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE INDEX idx_databases_order ON databases(sort_order, name);

CREATE TABLE notes (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL DEFAULT '',
    content    TEXT NOT NULL DEFAULT '',
    icon       TEXT,
    parent_id  TEXT REFERENCES notes(id) ON DELETE SET NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);
CREATE INDEX idx_notes_order ON notes(sort_order, updated_at);
