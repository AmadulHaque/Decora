-- 0009_ssh_key_sources.sql — remote SSH key folders configured per server user.

CREATE TABLE ssh_key_sources (
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    username   TEXT NOT NULL,
    folder     TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (server_id, username)
);
