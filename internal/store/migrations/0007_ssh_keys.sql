CREATE TABLE ssh_keys (
    id                   TEXT PRIMARY KEY,
    name                 TEXT NOT NULL,
    key_type             TEXT NOT NULL,
    fingerprint_sha256   TEXT NOT NULL UNIQUE,
    public_key           TEXT NOT NULL,
    comment              TEXT,
    has_private          INTEGER NOT NULL DEFAULT 0 CHECK (has_private IN (0,1)),
    passphrase_protected INTEGER NOT NULL DEFAULT 0 CHECK (passphrase_protected IN (0,1)),
    created_at           TEXT NOT NULL,
    last_used_at         TEXT
);

CREATE TABLE ssh_key_installs (
    id               TEXT PRIMARY KEY,
    key_id           TEXT NOT NULL REFERENCES ssh_keys(id) ON DELETE CASCADE,
    server_id        TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    remote_user      TEXT NOT NULL,
    installed_at     TEXT NOT NULL,
    last_verified_at TEXT,
    UNIQUE(key_id, server_id, remote_user)
);

CREATE INDEX idx_ssh_key_installs_key ON ssh_key_installs(key_id);
CREATE INDEX idx_ssh_key_installs_server ON ssh_key_installs(server_id);

ALTER TABLE servers ADD COLUMN ssh_key_id TEXT REFERENCES ssh_keys(id) ON DELETE SET NULL;
